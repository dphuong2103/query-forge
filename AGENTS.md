# Agent instructions

## This is a production server: never touch running services

This VPS (fruit-web) runs the live fruit-plus1 websites for real customers. The user only borrows its spare capacity for development. Treat everything that was already running here as off-limits, even if a task seems to call for changing it.

**Never do any of these:**

- Stop, restart, kill, reload or reconfigure any process or service you did not start yourself in this session. That includes the Docker containers `web_user`, `web_admin`, `nginx`, `docker-certbot-1` and `pheviet-worker-import-worker-1`, and the services `docker`, `containerd`, `nginx`, `fail2ban`, `sshd` and `ntp`.
- Run `docker` or `docker compose` commands, or `systemctl` commands for system services. The `orca` user has no access to them on purpose; do not look for ways around that.
- Read, edit, move or delete anything under `/home/fruits`, `/etc`, `/var`, `/root` or any path outside `/home/orca`. Production code and config live there.
- Use `sudo`, `su`, install system packages (`apt`), or change cron jobs, firewall rules, SSH settings or other users.
- Use more of the machine than a task needs. Do not leave runaway processes behind, do not fill the disk with large downloads, builds or logs, and do not run heavy load tests. The live sites share this CPU, memory and disk.

If a task can only be done by breaking one of these rules, stop and ask the user instead of finding a workaround.

**Allowed:** work inside `/home/orca` (projects live in `/home/orca/projects`), run dev servers and tests you start yourself, and stop the processes you started.

## Ports on this server

- **Never use these ports:** 80, 443, 3000, 3001 (production websites), 22 (SSH), 6768 (Orca).
- **Use a free port such as 5173, 8000, 8080 or 8765** for dev servers, and check first that it is free with `ss -tln | grep :<port>`.
- **Bind dev servers to `127.0.0.1`, not `0.0.0.0`.** Anything bound to all interfaces is reachable from the internet on this server. Examples: `vite --host 127.0.0.1 --port 5173`, `uvicorn app:app --host 127.0.0.1 --port 8000`, `python3 -m http.server 8765 --bind 127.0.0.1`.
- After starting a server, tell the user the port. They open it on their Mac with `vps-open <port>`.
