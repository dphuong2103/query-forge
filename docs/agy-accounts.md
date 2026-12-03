# Switching agy accounts

Agents in this project run the Antigravity CLI (`agy`) on the fruit-web VPS, as the `orca` user. They all share one Google login. This page explains how to see which account that is and how to change it.

## How it fits together

- **agy-switch** runs on the Mac. It is where Antigravity accounts are added, listed, and checked for quota. It cannot run on the VPS, because that server's Ubuntu 20.04 is too old for it.
- **agy-vps-switch** also runs on the Mac (`~/.local/bin/agy-vps-switch`). It copies the login of one agy-switch account to the VPS over SSH (host alias `fruit-web-orca`).
- On the VPS, agy keeps its login in `~/.gemini/antigravity-cli/antigravity-oauth-token`. If you log in directly on the VPS, that login is saved to `~/.gemini/antigravity-cli/accounts/` the first time you switch away from it, so you can switch back to it later.

## Everyday use (on the Mac)

List the accounts. The one the VPS uses now is marked with `*`:

```
agy-vps-switch
```

Switch the VPS to another account. The start of the email or of the agy-switch account ID is enough:

```
agy-vps-switch <email-or-id-prefix>
```

New agy sessions use the new account right away. Agents that are already running keep the old login until you restart them, so stop and relaunch them from Orca if you need them on the new account.

## Adding a new account

1. Add it in agy-switch on the Mac. Run `agy-switch` and use **Add Account**, or open AntiGravity Switch.app. Google sign-in and refresh-token import both work.
2. Run `agy-vps-switch` and check that the account is listed.
3. Run `agy-vps-switch <email>` to make the VPS use it.

To sign an account in directly on the VPS instead, open a terminal on the Mac and run `ssh -t fruit-web-orca '~/.local/bin/agy'`. Choose Google OAuth, open the link it prints, and paste the code back into that terminal. An Orca agent cannot do this for you, because Orca does not let agents type into login prompts.

## Using agy-switch on the Mac

```
agy-switch                          # interactive dashboard
agy-switch accounts list            # saved accounts
agy-switch quota <email>            # cached quota for one account
agy-switch switch <email> --target agy   # switch the Mac's own agy login
```

`agy-switch switch` only changes logins on the Mac. Use `agy-vps-switch` to change the login on the VPS.

## Troubleshooting

- **"Please verify your account in your browser"** means Google wants a one-time check on that account. Open the link while signed in as that account, finish the check, and try again.
- **To check that the VPS login works**, run:

  ```
  ssh fruit-web-orca 'cd ~/projects/query-forge && ~/.local/bin/agy -p "Reply with exactly: pong"'
  ```

  If it prints `pong`, the login works.
- **If `ssh fruit-web-orca ... failed`** appears, check that the SSH key `~/.ssh/personal` is present on the Mac and that the VPS is up.
- **Quota running out:** check the remaining quota with `agy-switch quota`, then use `agy-vps-switch` to move the VPS to an account that still has quota left.
