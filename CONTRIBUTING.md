# Como contribuir

A estrutura do projeto e os padrões de código estão em
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md). Decisões maiores ficam nos design docs de
[docs/design/](docs/design).

## Regras do projeto

- O Voilà é feito só em Go. Nenhum arquivo, ferramenta ou etapa usa Python.
- A página não tem etapa de compilação: HTML, CSS e módulos ES vão para o binário como estão.
- Tecnologia descontinuada (arquivada, sem suporte ou marcada como obsoleta) não entra.
- Toda função tem comentário de documentação no padrão Go.

## Fluxo

1. Toda mudança nasce de uma issue, com rótulo de tipo e marco da versão.
2. O trabalho é feito em um branch curto: `<tipo>/<numero-da-issue>-<resumo>`, por exemplo
   `feat/18-sse`.
3. O PR cita a issue (`Closes #18`), passa pela verificação automática e entra na `main` por
   *squash merge*.

## Commits e versões

Mensagens e títulos de PR seguem o
[Conventional Commits](https://www.conventionalcommits.org/pt-br/): `feat:`, `fix:`, `docs:`,
`refactor:`, `test:`, `ci:` e `chore:`. Um `!` depois do tipo, ou `BREAKING CHANGE:` no
corpo, marca quebra do contrato (`voila.yaml`, plano JSON ou API).

O [Release Please](https://github.com/googleapis/release-please-action) lê esses commits e
mantém aberto um PR de release com o `CHANGELOG.md` e a próxima versão. O merge desse PR cria a
tag e a release com o binário do Linux.

| Parte | Sobe quando |
| :--- | :--- |
| MAJOR | Muda a arquitetura ou quebra o contrato |
| MINOR | Entra recurso novo compatível |
| PATCH | Só correções |

## Antes do PR

```bash
gofmt -l .
golangci-lint run
go vet ./...
go test -race ./...
go build ./...
```

Para ver a tela com dados, use o pipeline de [examples/targets/](examples/targets).
