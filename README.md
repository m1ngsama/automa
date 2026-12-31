# automa

automa runs Docker Compose projects from one directory. Pick a project and an action in the terminal, or pass Compose arguments directly from a script.

## Get started

Use a POSIX shell and [Docker Compose](https://docs.docker.com/compose/install/). The interactive menu also needs [fzf 0.74.0 or later](https://github.com/junegunn/fzf#installation).

Keep `automa` and `VERSION` together. Each project lives in a directory next to them. A fresh checkout has no projects.

For example, create `blog/compose.yaml` with this content to try the CLI locally.

```yaml
services:
  web:
    image: nginx:alpine
    ports:
      - "127.0.0.1:8080:80"
```

Run these commands from the repository root. Neither command starts a container.

```sh
./automa list
./automa check
```

Run `./automa` in a terminal to open the menu. Type to filter, press Enter to select, or press Esc to cancel. Choose **Services** to see `web`. Choose **Start** to run the example, then open [localhost:8080](http://localhost:8080). Choose **Stop** to stop it.

## Run commands directly

Everything after the project name goes to `docker compose`. Direct commands work without fzf and preserve Compose output and exit codes.

```sh
./automa blog up --wait
./automa blog ps
./automa blog logs --tail 50
./automa blog stop
```

`./automa check` asks Compose for the active services in each project. It stops at the first invalid configuration or empty service list. It also fails if there are no projects. Use `./automa blog ps` to check running containers.

automa runs Compose in the selected directory. It clears inherited `COMPOSE_FILE`, `COMPOSE_PROJECT_NAME`, and `COMPOSE_ENV_FILES` so another project can't redirect the command. Set project-specific options in the project's `.env` or pass them explicitly.

## Maintain a project

Keep credentials, private host details, runtime data, and backups out of Git. Use empty values for secrets in `.env.example`. Document the versions you run, where the service stores data, and how you verified a restore.

Run `./tests/cli.sh` to check the CLI against temporary Compose projects. The tests use the Compose plugin without starting Docker Engine or pulling images.

[Changelog](CHANGELOG.md) · [MIT license](LICENSE)
