# AGENTS.md

Todas as definições, premissas e regras do Voilà estão em
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): estrutura do repositório, caminho dos dados,
contrato JSON, página, robustez, isolamento de falhas e padrões de código. Leia esse documento
inteiro antes de alterar ou revisar qualquer arquivo. Em caso de dúvida, ele prevalece sobre
este arquivo.

## Onde está cada coisa

| Assunto | Documento |
| :--- | :--- |
| Regras em vigor e funcionamento | [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) |
| Decisões e alternativas descartadas | [docs/design/](docs/design) |
| Fluxo de issues, branches, commits e versões | [CONTRIBUTING.md](CONTRIBUTING.md) |
| Uso, `voila.yaml` e plano JSON | [README.md](README.md) |
| Pipeline de exemplo para ver a tela com dados | [examples/targets/](examples/targets) |

## Verificação

Uma mudança só está pronta quando estes comandos passam sem aviso, na raiz do repositório:

```bash
gofmt -l .
go vet ./...
go test -race ./...
go build ./...
```

As dependências Go ficam em `vendor/`; nada é baixado na compilação.

## Na revisão, recuse

- Qualquer arquivo, ferramenta ou etapa em Python.
- Etapa de compilação para a página (npm, bundler, TypeScript gerando arquivo).
- Dependência, ação, imagem ou runtime arquivado, sem suporte ou obsoleto.
- Função ou identificador exportado sem comentário de documentação no padrão Go.
- Recurso que, ao falhar, derruba outra parte da tela ou do monitor.
- Mudança de contrato (`voila.yaml`, plano JSON ou API) sem `!` no commit e sem atualizar o
  `docs/ARCHITECTURE.md` no mesmo PR.
