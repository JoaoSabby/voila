# AGENTS.md

Guia para agentes que alteram ou revisam o Voilà. As regras do projeto ficam em dois
documentos, e este arquivo só resume o que é preciso para trabalhar com eficiência:

- [CONTRIBUTING.md](CONTRIBUTING.md): regras do projeto, fluxo de issues e branches, commits,
  versões e verificação antes do PR.
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): definições, premissas, caminho dos dados,
  contrato JSON, página, robustez, isolamento de falhas e padrões de código.

Leia os dois antes de alterar ou revisar qualquer arquivo. Se algo aqui divergir deles, eles
prevalecem.

## O que é o Voilà

Painel web que acompanha a execução de pipelines, independente da linguagem do pipeline. Um
binário Go único é o painel, que recebe o plano e o andamento por uma API HTTP (protocolo v1),
calcula o estado e o entrega em JSON a uma página embutida, e o agente (`voila agent`), que lê
o store do `targets`, o log e a telemetria na máquina do pipeline e envia ao painel. Roda em servidor sem
internet, muitas vezes atrás do proxy do RStudio Server.

## Mapa do código

| Caminho | O que fazer lá |
| :--- | :--- |
| `cmd/voila` | Comandos (`serve`, `start`, `stop`, `status`, `agent`, `version`) e montagem das peças; versão em `main.version` |
| `internal/config` | Leitura e validação do `voila.yaml` |
| `internal/daemon` | Serviço permanente e arquivo de pid |
| `internal/host` | Núcleos e memória lidos de `/proc` |
| `internal/protocol` | Tipos e validação do protocolo v1; exemplos de referência em `testdata/v1` |
| `internal/source` | Leitores do store, do log, da telemetria e do log do crew, usados pelo agente |
| `internal/agent` | `voila agent`: leitura das fontes, fila local, envio e sinal de vida |
| `internal/monitor` | Estado dos pipelines montado pelos registros (`State`), falhas isoladas (`keep`) e histórico |
| `internal/web` | Rotas da página (`/api/state`, `/api/events`, `/api/object`, `/api/history`), rotas `/v1/` e a página em `assets/` |
| `examples/targets` | Pipeline R de teste e Dockerfile; não faz parte do binário |
| `docs/design` | Decisões com alternativas descartadas; não reabra uma decisão registrada sem pedido |
| `vendor` | Dependências Go; não edite à mão, use `go mod vendor` |

## Verificação

Uma mudança só está pronta quando estes comandos passam sem aviso, na raiz do repositório:

```bash
gofmt -l .
go vet ./...
go test -race ./...
go build ./...
```

A compilação usa `vendor/` e não baixa nada. O CI roda também a conferência de tipos da página.

## Convenções que mais aparecem na revisão

- Identificadores em inglês; comentários, documentos, commits e textos da tela em português.
- Todo identificador exportado, e toda função, tem comentário de documentação no padrão Go,
  começando pelo nome.
- Erro devolvido com contexto (`fmt.Errorf("...: %w", err)`) e tratado uma única vez. Log com
  `log/slog`.
- Teste ao lado do código, em tabela de casos quando houver mais de um. Nada de `time.Sleep`
  real: o que depende de tempo usa `testing/synctest`.
- O JSON da API só cresce: campo novo é opcional, campo existente não muda de nome, tipo ou
  significado. Mudança de struct exige o mesmo campo no JSDoc do `app.js`
  (`TestPageTypesMatchState` confere).
- A página não tem etapa de compilação e usa caminhos relativos (`api/state`), por causa do
  proxy.
- Biblioteca externa fica atrás de um único arquivo do projeto.

## Na revisão, recuse

- Qualquer arquivo, ferramenta ou etapa em Python.
- Etapa de compilação para a página (npm, bundler, TypeScript gerando arquivo).
- Dependência, ação, imagem ou runtime arquivado, sem suporte ou obsoleto.
- Função ou identificador exportado sem comentário de documentação.
- Recurso que, ao falhar, derruba outra fonte, outro painel ou o monitor.
- `NaN`, infinito ou `null` no lugar de lista vazia chegando ao JSON.
- Mudança de contrato (`voila.yaml`, plano JSON ou API) sem `!` no commit.
- Código "para o futuro": opção, configuração ou abstração que ninguém pediu.

## Ao propor mudanças

- Comece pela issue do marco correspondente; o título do PR segue o Conventional Commits.
- Mudança na página precisa comparar a tela antes e depois nos cenários concluído, erro,
  cancelado e pulado do pipeline de exemplo.
- Correção de defeito começa por um teste que o reproduz.
