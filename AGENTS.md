# Agent instructions

## Ports on this server

This VPS (fruit-web) also runs the live fruit-plus1 websites. Dev servers must not disturb them.

- **Never use these ports:** 80, 443, 3000, 3001 (production websites), 22 (SSH), 6768 (Orca). Do not stop, restart or reconfigure the processes on them, and do not touch Docker, nginx or anything under `/home/fruits`.
- **Use a free port such as 5173, 8000, 8080 or 8765** for dev servers, and check first that it is free with `ss -tln | grep :<port>`.
- **Bind dev servers to `127.0.0.1`, not `0.0.0.0`.** Anything bound to all interfaces is reachable from the internet on this server. Examples: `vite --host 127.0.0.1 --port 5173`, `uvicorn app:app --host 127.0.0.1 --port 8000`, `python3 -m http.server 8765 --bind 127.0.0.1`.
- After starting a server, tell the user the port. They open it on their Mac with `vps-open <port>`.
