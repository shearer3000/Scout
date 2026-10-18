# Hosting Scout on Windows with IIS

`http://scout.demo` -> IIS port 80 -> Scout on `127.0.0.1:18080`.

## 1. Install tools

- Install IIS, URL Rewrite, and Application Request Routing (ARR).
- Download [WinSW v2.12.0](https://github.com/winsw/winsw/releases/tag/v2.12.0)
  (`WinSW-x64.exe`) and rename it to `ScoutService.exe`.

## 2. Build and deploy

- On your Windows development machine, run `go build -o scout.exe .\cmd\web`.
- Put `scout.exe`, `ScoutService.exe`, and [ScoutService.xml](ScoutService.xml)
  in `C:\Apps\Scout`. Keep these separate from the IIS site directory.

## 3. Install the service

- In Administrator PowerShell, from `C:\Apps\Scout`, run
  `.\ScoutService.exe install`. Configure a low-privilege service account with
  application read/execute, log write, and required outbound network permissions.
- Run `.\ScoutService.exe start`. The XML enables automatic startup and sets
  `SCOUT_ADDR=127.0.0.1:18080` and `SCOUT_SECURE_COOKIES=false`.

## 4. Enable IIS proxying

- Select the IIS **server node** -> **Application Request Routing Cache** ->
  **Server Proxy Settings** -> tick **Enable proxy**.
- Open **Configuration Editor** -> `system.webServer/proxy` ->
  set **preserveHostHeader=True**. Apply both settings; they are server-wide.

## 5. Create the HTTP site

- Create an IIS site at `C:\inetpub\ScoutProxy` with a dedicated **No Managed Code**
  pool and an **HTTP / port 80 / scout.demo** binding. Do not require HTTPS yet.
- Copy [web.config](web.config) into that directory; it proxies to
  `http://127.0.0.1:18080`.

## 6. Resolve and test

- As Administrator, add `127.0.0.1 scout.demo` to
  `C:\Windows\System32\drivers\etc\hosts`, then open `http://scout.demo`.
- Test a crawl, progress, results, replay, clearing, and service startup after reboot.

## Notes

- Keep this HTTP demo local/trusted: no encryption or app login. Keep port 18080
  private; other clients need DNS/hosts pointing to your LAN IP and firewall access
  to port 80.
- Development keeps port 8080. Use a dedicated hostname, not `/scout`; `.app`
  hostnames require HTTPS in browsers (`.test` is reserved for local testing).
- Restarts lose in-memory sessions/results. Monitor crawl logs under
  `C:\Apps\Scout\logs`; browsers need access to the UI CDNs.
- Update by stopping the service, replacing the rebuilt executable, and starting it.
  For HTTPS later, add a trusted IIS certificate/binding and set
  `SCOUT_SECURE_COOKIES=true`.
