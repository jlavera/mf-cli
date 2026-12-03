# Using `mf` — Practical Guide

## Getting Started

### 1. Build the binary

```bash
go build -o mf .
```

Move it somewhere in your `$PATH` for global access:

```bash
sudo mv mf /usr/local/bin/
```

### 2. Initialize your project

Navigate to your project directory (where your `docker-compose.yml` lives) and run:

```bash
mf init
```

This scans your compose file, detects all services, and generates an `mf.yaml` config file. You'll see output like:

```
📄 Found compose file: /home/user/my-project/docker-compose.yml

✅ Scanned docker-compose.yml — found 6 services

  web           → python
  db            → postgres (db: myapp, user: postgres)
  redis         → redis
  celery_worker → celery_worker
  celery_flower → flower
  nginx         → proxy

✅ Generated mf.yaml
```

#### Options

```bash
# Point to a specific compose file
mf init --file path/to/docker-compose.prod.yml

# Use a custom env file (default: .env; stored in mf.yaml; passed as docker-compose --env-file)
mf init --env-file .env.dev

# Overwrite existing mf.yaml without prompting
mf init --force

# Install shell completions for $SHELL without prompting (e.g. in scripts)
mf init --completions
```

At the end of `mf init`, an interactive terminal asks whether to install tab completions for your shell and shows the destination (zsh: Homebrew's `site-functions/_mf` if present, else `~/.zsh/completions/_mf`; bash: `~/.bash_completion.d/mf`; fish: `~/.config/fish/completions/mf.fish`). Answering no, or running without a terminal, writes nothing outside the project — it just prints the `mf completion <shell> --help` hint. See [Shell Completions](#shell-completions) to set them up manually.

### 3. Review and tweak `mf.yaml`

The generated config will look something like this:

```yaml
project: my-project
compose_file: docker-compose.yml
services:
  - name: web
    type: python
  - name: db
    type: postgres
    db_name: myapp
    db_user: postgres
  - name: redis
    type: redis
  - name: celery_worker
    type: celery_worker
  - name: celery_flower
    type: flower
  - name: frontend
    type: nodejs
    path: ./frontend
    package_manager: npm
e2e:
  path: ./e2e
  framework: playwright
  browser: chromium
```

You can add script paths or adjust any detected values:

```yaml
scripts:
    pre_commit: ./scripts/pre-commit-docker.sh
    pre_commit_local: ./scripts/pre-commit-local-docker.sh
```

---

## Daily Workflow

### Starting your dev environment

```bash
# Start everything
mf up

# Start specific services only
mf up web db redis

# Check logs
mf logs

# Logs for a specific service
mf logs web
```

### Compose profiles

If your compose file gates services behind [profiles](https://docs.docker.com/compose/how-tos/profiles/), enable them with the global `--profile` flag (comma-separated, works on any command):

```bash
mf up --profile debug
mf up --profile debug,tools
mf logs --profile debug
```

To always enable certain profiles for the project, list them in `mf.yaml`:

```yaml
profiles:
  - debug
  - tools
```

Profiles from the flag and the config are merged (duplicates removed) and forwarded to docker-compose as repeated `--profile` flags.

### Stopping work

```bash
# Stop containers (keeps them around for quick restart)
mf stop

# Stop and remove containers
mf down

# Nuclear option — remove containers AND volumes (data reset)
mf clean
```

### Rebuilding after dependency changes

```bash
# Rebuild all services
mf rebuild

# Rebuild just the backend
mf rebuild web

# Rebuild with a full reset (removes volumes first)
mf rebuild --clean
mf rebuild -c

# Rebuild using the build cache (faster; default is --no-cache)
mf rebuild --cache web

# Build without the nuclear option
mf build web
mf build --no-cache web
```

---

## Working with Containers

### Getting a shell

```bash
# Shell into the backend service
mf shell

# Shell into a specific service
mf shell db

# Forward extra args to the shell (flags starting with `-` pass through automatically)
mf shell -c "ls /app"
mf shell web -c "env"
```

### Database access

```bash
# Open psql (or mysql/mongosh depending on your db type)
mf psql

# Run a one-off query — extra flags are forwarded to the underlying client
mf psql -c "\dt"
mf psql mydb -c "SELECT 1"

# Use `--` to forward a positional arg (otherwise it's treated as a service name)
mf psql -- some-positional
```

This uses the service's `type`, `db_name`, and `db_user` from your `mf.yaml` to build the right command. For a postgres service, it runs:

```
docker-compose exec db psql -U postgres -d myapp
```

### Redis

```bash
mf redis-cli

# Forward flags or commands to redis-cli
mf redis-cli -n 1
mf redis-cli PING
```

---

## Local DNS & HTTPS (macOS)

Instead of remembering `localhost:3000`, `localhost:3001`, etc., reach each service by name over HTTPS: `https://web.my-project.mf`, `https://api.my-project.mf`. This feature is **macOS only** and ships entirely inside the `mf` binary — no Homebrew, dnsmasq, mkcert, or Docker proxy containers required.

### How it works (the 30-second version)

```
Browser → https://web.my-project.mf
   │
   │  1. macOS sees ".mf" and (via /etc/resolver/mf) asks mf's DNS server
   │  2. DNS server answers 127.0.0.1
   │  3. Browser connects to 127.0.0.1:443 with Host: web.my-project.mf
   │  4. mf's reverse proxy matches the host and forwards to localhost:3000
   ▼
Your container
```

- A small **DNS daemon** resolves `*.<tld>` (default `*.mf`) to `127.0.0.1`.
- A **reverse proxy** on ports 80/443 routes by hostname to the published container port, terminating HTTPS with a locally-trusted certificate.

Both run as root system services (macOS LaunchDaemons) so they survive reboots and can bind privileged ports / write to `/etc/resolver`.

### Step 1 — Install the machine-wide services (once)

```bash
sudo mf dns install
sudo mf proxy install
```

These require administrator access because they:

- `mf dns install` — write `/etc/resolver/mf` (tells macOS to send `*.mf` lookups to mf) and install a DNS LaunchDaemon.
- `mf proxy install` — add a local HTTPS certificate authority to your System keychain and install a proxy LaunchDaemon that binds ports 80/443.

If you run them without `sudo`, `mf` prints exactly what it needs and why, then re-runs itself under `sudo` (you'll get the standard password prompt). You only do this once per machine; the services auto-start on every boot.

### Step 2 — Enable DNS for a project

During `mf init` you'll be asked "Enable local DNS?" — answering yes adds this to your `mf.yaml`:

```yaml
dns:
  enabled: true       # required to turn the feature on
  tld: mf             # hostname suffix → web.my-project.mf  (default: mf)
  address: 127.0.0.1  # IP the DNS server returns           (default: 127.0.0.1)
```

You can also add the block by hand. If `dns.enabled` is absent or `false`, nothing changes — `mf up`/`down` behave exactly as before.

### Step 3 — Start your stack

```bash
mf up
```

For every service that publishes a port, `mf` registers a route and prints it:

```
🌐 Local DNS routes:
   https://web.my-project.mf → http://localhost:3000
   https://api.my-project.mf → http://localhost:3001
```

Open `https://web.my-project.mf` in your browser — the certificate is already trusted. `mf down` removes the project's routes. The proxy picks up route changes within a couple of seconds (it polls the routes directory), so there's no daemon restart on `up`/`down`.

### Hostnames

The auto-derived format is `<service>.<compose-project>.<tld>`. The compose-project segment comes from the `name:` field in your compose file, or the directory name. This keeps multiple projects from colliding:

```
project "shop":  web.shop.mf,  api.shop.mf
project "blog":  web.blog.mf,  api.blog.mf
```

Override or opt out per service in `mf.yaml`:

```yaml
services:
  - name: admin
    type: nodejs
    hostname: backoffice.my-project.mf   # use this exact hostname
  - name: worker
    type: celery_worker
    hostname: false                      # never give this service a hostname
```

Services without a published port are skipped automatically — there's nothing to proxy to.

The service hostname routes to its first published HTTP port. The proxy only speaks HTTP to backends, so non-HTTP ports (gRPC, Postgres, Redis, …) can't be reached through it.

### Named ports

To reach several ports of one service, name them with the compose long port syntax. Each named port gets its own subdomain, `<port-name>.<service-hostname>`:

```yaml
# docker-compose.yml
services:
  temporal_server:
    ports:
      - name: ui
        target: 8233
        published: "8233"
      - name: grpc
        target: 7233
        published: "7233"
        app_protocol: grpc
```

```
https://ui.temporal_server.topline.mf  → localhost:8233
https://temporal_server.topline.mf     → localhost:8233   (first HTTP port)
```

- Ports whose `app_protocol` is anything other than `http`/`https` (e.g. `grpc`) get no route. Connect to them on `localhost:<port>` directly.
- A `hostname:` override becomes the base, e.g. `ui.backoffice.my-project.mf`.
- Use lowercase letters, digits and hyphens in port names, since they become part of the hostname.
- `mf status` lists named routes under each service. It warns when a service publishes more than one port but some are unnamed, because only the default port is reachable then.

### Multiple projects & TLD conflicts

The DNS resolver file (`/etc/resolver/<tld>`) is the single source of truth and is shared by all projects. If a second project tries to `mf dns install` a `tld` that's already mapped to a different address, `mf` refuses with a clear error instead of silently clobbering it. Projects that share the same `tld`/`address` just work together.

### Managing the daemons

```bash
# DNS
mf dns status              # running? show resolver config + a live test lookup
mf dns stop                # stop the daemon now (sudo; comes back on next boot)
mf dns uninstall           # remove resolver file + daemon entirely (sudo)

# Proxy
mf proxy status            # running? list every active route across all projects
mf proxy stop              # stop the daemon now (sudo; comes back on next boot)
mf proxy uninstall         # untrust the CA + remove the daemon (sudo)
```

`stop` is a temporary pause (handy if you need port 80/443 for something else); `uninstall` is the full teardown.

### Where things live

| Path                                         | What                                        |
| -------------------------------------------- | ------------------------------------------- |
| `/etc/resolver/<tld>`                        | Tells macOS to resolve `*.<tld>` via mf     |
| `/Library/LaunchDaemons/com.mf-cli.dns.plist`   | DNS service definition                   |
| `/Library/LaunchDaemons/com.mf-cli.proxy.plist` | Proxy service definition                 |
| `/Library/Application Support/mf/ca/`        | Local HTTPS certificate authority           |
| `/Library/Application Support/mf/routes/`    | One JSON file per project with its routes   |

### Troubleshooting

- **`https://…mf` doesn't resolve** — run `mf dns status`. If the daemon isn't running, `sudo mf dns start` or re-run `sudo mf dns install`. Confirm `/etc/resolver/<tld>` exists.
- **Browser shows a certificate warning** — re-run `sudo mf proxy install` to (re)trust the CA, and fully restart the browser.
- **`502 no route for host`** — the service isn't started or doesn't publish a port. Check `mf status` and `mf proxy status`; make sure the service has a `ports:` mapping in compose.
- **Logs** — the daemons log to `/tmp/mf-dns.log` and `/tmp/mf-proxy.log`.

---

## Celery Workers

```bash
mf celery start       # Start all services with type: celery_worker/celery_beat
mf celery stop        # Stop workers
mf celery restart     # Restart workers
mf celery logs        # Follow worker logs

mf flower logs        # Follow Flower dashboard logs
```

---

## Running Project Tasks

`mf run <service> <task> [args...]` runs a task inside the service's container (via `docker-compose exec`). It works for `nodejs`, `java` and `dotnet` services.

### Node.js (package.json scripts)

```bash
mf run frontend install   # npm install (or yarn/pnpm)
mf run frontend dev       # npm run dev
mf run frontend build     # npm run build
mf run frontend lint      # npm run lint
mf run api test --watch   # npm run test --watch
```

### Java (Maven)

Tasks are Maven lifecycle phases and plugin goals. `mf` uses `./mvnw` when the project has a Maven wrapper, otherwise `mvn` (set with `package_manager:`).

```bash
mf run billing test                       # mvn test
mf run billing clean install -DskipTests  # phases/goals can be chained; flags are forwarded
mf run billing spring-boot:run            # plugin goal
mf run billing flyway:migrate
```

### .NET (dotnet CLI)

Tasks are `dotnet` CLI commands, plus the commands of local tools declared in `.config/dotnet-tools.json` (for example `dotnet-ef` gives `ef`). Arguments are forwarded as-is, so pass a solution or project the way `dotnet` expects it.

```bash
mf run bridge restore                      # dotnet restore
mf run bridge build Bridge.slnx            # dotnet build Bridge.slnx
mf run bridge test                         # dotnet test
mf run bridge format --verify-no-changes   # dotnet format --verify-no-changes
mf run bridge watch run --project src/Api  # dotnet watch run --project src/Api
mf run bridge ef database update           # local tool: dotnet ef database update
```

Tasks run inside the container, so it needs the .NET SDK (`mcr.microsoft.com/dotnet/sdk`). The usual production Dockerfile ends on the runtime-only `aspnet` image; `mf init` warns when a .NET service runs on `aspnet`, `runtime` or `runtime-deps`.

Tab completion lists `nodejs`/`java`/`dotnet` services, then the tasks for the chosen service:

- **Node.js** — scripts from `package.json`, plus `install`
- **Java** — lifecycle phases (`clean`, `validate`, `compile`, `test`, `package`, `verify`, `install`, `deploy`) plus goals of well-known plugins declared in `pom.xml` (Spring Boot, Quarkus, Jetty, Flyway, Liquibase, exec, Spotless, Checkstyle, Jib, Micronaut). After the first task, completion keeps offering the remaining ones.
- **.NET** — `build`, `clean`, `format`, `pack`, `publish`, `restore`, `run`, `test`, `tool`, `watch`, plus local tools from `.config/dotnet-tools.json`

### Ambiguous project types

`mf init` runs every detector (command, image, Dockerfile `FROM` lines, `package.json`/`pom.xml`/`*.csproj`/`*.sln`). If more than one technology matches, it leaves `type` empty and prints a warning — set `type: nodejs`, `type: java` or `type: dotnet` (etc.) in `mf.yaml` yourself.

### Unknown types

Every command that reads `mf.yaml` prints a warning for a service whose `type` mf doesn't know (usually a typo), listing the valid types. The command still runs. An empty `type` is not reported.

---

## E2E Testing

All commands run in the directory specified by `e2e.path`.

```bash
# First time setup
mf e2e install            # Installs deps + Playwright browsers

# Run tests
mf e2e run                # All tests
mf e2e run -f tests/smoke.spec.ts        # Specific file
mf e2e run --project approval            # Specific Playwright project

# Interactive modes
mf e2e ui                 # Playwright UI mode
mf e2e headed             # Visible browser
mf e2e debug              # Debug mode

# View results
mf e2e report             # Open the HTML report
```

---

## Pre-commit Hooks

Tests, formatting, and linting are service-scoped — run them through each service's own scripts with `mf run <service> <script>` (e.g. `mf run api test`).

```bash
mf pre-commit             # Run scripts.pre_commit
mf pre-commit --all       # Run on all files
mf pre-commit --local     # Run scripts.pre_commit_local
```

---

## AI Agent Rule

If you use an AI coding assistant (Cursor, Claude, etc.), `mf rule` gives you a ready-to-paste
guide that teaches it to drive this project through `mf` instead of raw `docker`/`docker-compose`.

```bash
# Print the rule (write it straight to a file)
mf rule > .cursor/rules/mf.md
mf rule > AGENTS.md

# Or copy it to your clipboard, then paste into your assistant's setup
mf rule --copy
```

Good places to put it: a [Cursor rule](https://docs.cursor.com/context/rules) under `.cursor/rules/`,
an `AGENTS.md` / `CLAUDE.md` at the repo root, or any system/project prompt. If the clipboard isn't
available (e.g. over SSH), `mf rule --copy` falls back to printing so you can copy it manually.

---

## Shell Completions

`mf init` can install these for you (it asks first, or use `mf init --completions`). To set them up manually:

```bash
# Bash
mf completion bash > /etc/bash_completion.d/mf

# Zsh (add to your .zshrc)
mf completion zsh > "${fpath[1]}/_mf"

# Fish
mf completion fish > ~/.config/fish/completions/mf.fish
```

After sourcing, you get tab completion for all commands and flags:

```
$ mf <TAB>
build    celery   clean    completion  down   e2e ...

$ mf celery <TAB>
logs   restart   start   stop

$ mf run frontend <TAB>
build   dev   install   lint   test

$ mf run billing spring-boot:<TAB>
build-image   run
```

---

## Using a Custom Config Path

By default, `mf` looks for `mf.yaml` in the current directory. You can point to a different config:

```bash
mf --config path/to/my-config.yaml up
```

---

## Extending the Image Matcher

When `mf init` doesn't recognize a service image, you can add support by editing `internal/compose/parser.go`. Add an entry to `DefaultMatchers`:

```go
var DefaultMatchers = []ImageMatcher{
    // ... existing matchers ...
    {
        Patterns:    []string{"clickhouse", "yandex/clickhouse-server"},
        ServiceType: "clickhouse",
        EnvMappings: map[string]string{
            "CLICKHOUSE_DB":   "db_name",
            "CLICKHOUSE_USER": "db_user",
        },
    },
}
```

Rebuild with `go build -o mf .` and your new service type will be detected.

---

## Tips

- **Commit `mf.yaml`** to your repo so the whole team uses the same config
- **Add `mf` binary to `.gitignore`** if you build it locally
- Run `mf --help` or `mf <command> --help` anytime — every command has built-in documentation
- The CLI passes through to `docker-compose`, so all standard compose behavior applies
