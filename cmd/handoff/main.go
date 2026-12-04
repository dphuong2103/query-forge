package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/orca/query-forge/internal/ai"
	"github.com/orca/query-forge/internal/config"
	"github.com/orca/query-forge/internal/db"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/handoff"
	"github.com/orca/query-forge/internal/observability"
	"github.com/orca/query-forge/internal/site"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "handoff error: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`QueryForge Handoff CLI (file-based prompt pack workflow)

Usage:
  handoff list [--step <step>] [--status pending|imported|all]
  handoff export [--dir ./handoff] [--step <step>] [--job <uuid>]
  handoff import [--dir ./handoff] [--file <output-file>]
  handoff run-api --job <uuid> --provider anthropic|openai|gemini [--model <name>] [--dir ./handoff]`)
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return nil
	}
	sub := args[0]
	switch sub {
	case "list":
		return runList(args[1:])
	case "export":
		return runExport(args[1:])
	case "import":
		return runImport(args[1:])
	case "run-api":
		return runAPI(args[1:])
	case "-h", "--help", "help":
		usage()
		return nil
	default:
		usage()
		return fmt.Errorf("unknown subcommand %q", sub)
	}
}

func openDeps(ctx context.Context) (*sqlc.Queries, *handoff.Service, func(), error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, nil, err
	}
	logger := observability.NewLogger("warn", os.Stderr)
	pool, err := db.OpenPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, nil, nil, err
	}
	queries := sqlc.New(pool)
	svc := handoff.NewService(pool, queries, nil, nil, logger)
	return queries, svc, pool.Close, nil
}

func outputExt(expectedFormat string) string {
	if expectedFormat == handoff.FormatMarkdownFrontmatter {
		return ".md"
	}
	return ".json"
}

func promptFilePath(dir string, job sqlc.LlmHandoffJob) string {
	return filepath.Join(dir, "prompts", fmt.Sprintf("%s-%s.md", job.Step, job.ID.String()[:8]))
}

func outputFilePath(dir string, job sqlc.LlmHandoffJob) string {
	return filepath.Join(dir, "outputs", fmt.Sprintf("%s-%s%s", job.Step, job.ID.String()[:8], outputExt(job.ExpectedFormat)))
}

func renderExportedPromptFile(job sqlc.LlmHandoffJob, outPath string) string {
	var b strings.Builder
	b.WriteString(job.PromptPackMarkdown)
	b.WriteString("\n\n---\n\n")
	b.WriteString("## Yêu cầu ghi file đầu ra (Local Terminal Workflow)\n\n")
	fmt.Fprintf(&b, "- **Ghi kết quả trực tiếp vào file:** `%s`\n", outPath)
	fmt.Fprintf(&b, "- **Định dạng file bắt buộc:** `%s` (chỉ ghi nội dung đúng định dạng schema ở trên, không thêm lời giải thích ngoài schema).\n", job.ExpectedFormat)
	fmt.Fprintf(&b, "- **Job ID bắt buộc trong file đầu ra:** `%s`\n", job.ID.String())
	return b.String()
}

func runList(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	step := fs.String("step", "", "filter by step")
	status := fs.String("status", "pending", "filter by status (pending|imported|all)")
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx := context.Background()
	queries, _, cleanup, err := openDeps(ctx)
	if err != nil {
		return err
	}
	defer cleanup()

	siteRow, err := queries.GetSiteBySlug(ctx, site.DefaultSiteSlug)
	if err != nil {
		return err
	}
	st := *status
	if st == "all" {
		st = ""
	}
	jobs, err := queries.ListHandoffJobsBySite(ctx, sqlc.ListHandoffJobsBySiteParams{
		SiteID:  siteRow.ID,
		Column2: strings.TrimSpace(*step),
		Column3: strings.TrimSpace(st),
	})
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(jobs)
	}
	if len(jobs) == 0 {
		fmt.Println("No matching handoff jobs found.")
		return nil
	}
	fmt.Printf("%-36s  %-20s  %-9s  %-5s  %-20s\n", "JOB_ID", "STEP", "STATUS", "ITEMS", "FORMAT")
	for _, j := range jobs {
		fmt.Printf("%-36s  %-20s  %-9s  %-5d  %-20s\n", j.ID.String(), j.Step, j.Status, j.ItemCount, j.ExpectedFormat)
	}
	return nil
}

func runExport(args []string) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	dir := fs.String("dir", "./handoff", "workspace directory for prompts/outputs/archive")
	step := fs.String("step", "", "optional step filter")
	jobIDStr := fs.String("job", "", "optional single job UUID")
	if err := fs.Parse(args); err != nil {
		return err
	}

	absDir, err := filepath.Abs(*dir)
	if err != nil {
		return err
	}
	for _, sub := range []string{"prompts", "outputs", "archive"} {
		if err := os.MkdirAll(filepath.Join(absDir, sub), 0o755); err != nil {
			return err
		}
	}

	ctx := context.Background()
	queries, _, cleanup, err := openDeps(ctx)
	if err != nil {
		return err
	}
	defer cleanup()

	var jobs []sqlc.LlmHandoffJob
	if strings.TrimSpace(*jobIDStr) != "" {
		jid, err := uuid.Parse(strings.TrimSpace(*jobIDStr))
		if err != nil {
			return fmt.Errorf("invalid --job uuid: %w", err)
		}
		j, err := queries.GetHandoffJobByID(ctx, jid)
		if err != nil {
			return err
		}
		jobs = []sqlc.LlmHandoffJob{j}
	} else {
		siteRow, err := queries.GetSiteBySlug(ctx, site.DefaultSiteSlug)
		if err != nil {
			return err
		}
		jobs, err = queries.ListHandoffJobsBySite(ctx, sqlc.ListHandoffJobsBySiteParams{
			SiteID:  siteRow.ID,
			Column2: strings.TrimSpace(*step),
			Column3: "pending",
		})
		if err != nil {
			return err
		}
	}

	if len(jobs) == 0 {
		fmt.Println("No pending handoff jobs to export.")
		return nil
	}

	for _, j := range jobs {
		pPath := promptFilePath(absDir, j)
		oPath := outputFilePath(absDir, j)
		content := renderExportedPromptFile(j, oPath)
		if err := os.WriteFile(pPath, []byte(content), 0o644); err != nil {
			return err
		}
		fmt.Printf("EXPORTED\t%s\t%s\t%s\t%s\n", j.ID.String(), j.Step, pPath, oPath)
	}
	return nil
}

func runImport(args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	dir := fs.String("dir", "./handoff", "workspace directory for prompts/outputs/archive")
	filePath := fs.String("file", "", "specific output file to import (default: all files in <dir>/outputs)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	absDir, err := filepath.Abs(*dir)
	if err != nil {
		return err
	}
	archiveDir := filepath.Join(absDir, "archive")
	_ = os.MkdirAll(archiveDir, 0o755)

	var files []string
	if strings.TrimSpace(*filePath) != "" {
		absFile, err := filepath.Abs(strings.TrimSpace(*filePath))
		if err != nil {
			return err
		}
		files = []string{absFile}
	} else {
		entries, err := os.ReadDir(filepath.Join(absDir, "outputs"))
		if err != nil {
			return fmt.Errorf("read outputs dir: %w", err)
		}
		for _, e := range entries {
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			files = append(files, filepath.Join(absDir, "outputs", e.Name()))
		}
	}

	if len(files) == 0 {
		fmt.Println("No output files found to import.")
		return nil
	}

	ctx := context.Background()
	_, svc, cleanup, err := openDeps(ctx)
	if err != nil {
		return err
	}
	defer cleanup()

	var failed int
	for _, f := range files {
		rawBytes, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintf(os.Stderr, "FAIL %s: read error: %v\n", f, err)
			failed++
			continue
		}
		jobID, err := handoff.ExtractJobID(string(rawBytes))
		if err != nil {
			fmt.Fprintf(os.Stderr, "FAIL %s: could not extract job_id: %v\n", f, err)
			failed++
			continue
		}
		res, err := svc.ImportResult(ctx, jobID, string(rawBytes), pgtype.UUID{})
		if err != nil {
			var ve *handoff.ValidationError
			if errors.As(err, &ve) {
				fmt.Fprintf(os.Stderr, "REJECTED %s (job %s):\n", filepath.Base(f), jobID.String())
				for _, msg := range ve.Errors {
					fmt.Fprintf(os.Stderr, "  - %s\n", msg)
				}
			} else {
				fmt.Fprintf(os.Stderr, "FAIL %s (job %s): %v\n", filepath.Base(f), jobID.String(), err)
			}
			failed++
			continue
		}

		// Move imported output & matching prompt file into archive/
		_ = os.Rename(f, filepath.Join(archiveDir, filepath.Base(f)))
		pPath := promptFilePath(absDir, res.Job)
		if _, statErr := os.Stat(pPath); statErr == nil {
			_ = os.Rename(pPath, filepath.Join(archiveDir, "prompt-"+filepath.Base(pPath)))
		}
		summaryBytes, _ := json.Marshal(res.Summary)
		fmt.Printf("IMPORTED %s -> job=%s step=%s summary=%s\n", filepath.Base(f), res.Job.ID.String(), res.Job.Step, string(summaryBytes))
	}

	if failed > 0 {
		return fmt.Errorf("%d file(s) failed validation/import", failed)
	}
	return nil
}

func runAPI(args []string) error {
	fs := flag.NewFlagSet("run-api", flag.ContinueOnError)
	jobIDStr := fs.String("job", "", "handoff job UUID (required)")
	provider := fs.String("provider", "", "LLM API provider: anthropic|openai|gemini (required)")
	model := fs.String("model", "", "optional model override")
	dir := fs.String("dir", "./handoff", "workspace directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	jid, err := uuid.Parse(strings.TrimSpace(*jobIDStr))
	if err != nil {
		return errors.New("--job <uuid> is required")
	}
	if strings.TrimSpace(*provider) == "" {
		return errors.New("--provider anthropic|openai|gemini is required")
	}

	ctx := context.Background()
	queries, _, cleanup, err := openDeps(ctx)
	if err != nil {
		return err
	}
	defer cleanup()

	job, err := queries.GetHandoffJobByID(ctx, jid)
	if err != nil {
		return err
	}
	siteRow, err := queries.GetSiteByID(ctx, job.SiteID)
	if err != nil {
		return err
	}
	spentToday, err := queries.SumDailyAPISpend(ctx, sqlc.SumDailyAPISpendParams{
		SiteID: siteRow.ID, Category: "ai",
	})
	if err != nil {
		return err
	}
	if spentToday >= siteRow.DailyAiBudgetUsd {
		return fmt.Errorf("daily AI budget cap reached ($%.4f / $%.4f)", spentToday, siteRow.DailyAiBudgetUsd)
	}

	router := ai.NewProviderRouterFromEnv()
	sysPrompt := "Bạn là trợ lý biên tập kỹ thuật chính xác. Chỉ xuất đúng định dạng đầu ra yêu cầu trong Prompt Pack (JSON hoặc Markdown có YAML front-matter + bảng Claims-to-Sources), không thêm lời giải thích bên ngoài."
	text, tin, tout, costUSD, err := router.CompleteRawPrompt(ctx, *provider, *model, sysPrompt, job.PromptPackMarkdown)
	if err != nil {
		return err
	}

	_, _ = queries.InsertAPISpendLog(ctx, sqlc.InsertAPISpendLogParams{
		SiteID:    siteRow.ID,
		Category:  "ai",
		Provider:  strings.ToLower(strings.TrimSpace(*provider)),
		Operation: "handoff_api_" + job.Step,
		CostUsd:   costUSD,
		TokensIn:  int32(tin),
		TokensOut: int32(tout),
		RefID:     job.ID.String(),
	})

	absDir, err := filepath.Abs(*dir)
	if err != nil {
		return err
	}
	_ = os.MkdirAll(filepath.Join(absDir, "outputs"), 0o755)
	outPath := outputFilePath(absDir, job)
	if err := os.WriteFile(outPath, []byte(text), 0o644); err != nil {
		return err
	}
	fmt.Printf("API_OUTPUT_WRITTEN %s (tokens=%d/%d, est_cost=$%.4f)\n", outPath, tin, tout, costUSD)
	return nil
}
