# Arquitetura e padrões do Voilà

Regras que valem para todo o código do repositório. Decisão com
alternativas e histórico fica em `docs/design/`; aqui fica só a regra em vigor. Mudar uma regra
é mudar este arquivo, no mesmo PR que a aplica.

## 1. Princípios

1. **Simples de forma sustentável.** Entra o mínimo que resolve um problema existente.
   O custo que conta é o de manter e evoluir, não só o de escrever.
2. **Estável e mantido.** Não entra dependência, formato, ação do GitHub, imagem ou runtime
   arquivado, obsoleto ou sem suporte. A situação é conferida na fonte oficial antes de usar e
   em toda release.
3. **Falha prevista.** Toda fonte pode faltar, vir vazia, truncada ou corrompida. Ver a seção 5.
4. **Mudança isolada.** Recurso novo não pode causar erro em outra parte. Ver a seção 6.
5. **Binário único e sem internet.** Tudo que a página usa vai embutido no binário.
6. **ZERO Python.** Em código, ferramentas, testes e CI.

## 2. Caminho dos dados

```mermaid
flowchart LR
  store["Store do targets, log, telemetria e log do crew"] --> source["internal/source"]
  source --> agent["internal/agent (voila agent)"]
  agent -->|"protocolo v1 (internal/protocol)"| web
  outra["Outra ferramenta"] -->|"protocolo v1"| web
  web["internal/web"] --> monitor["internal/monitor"]
  host["internal/host"] --> monitor
  monitor --> historico["Histórico em JSON"]
  monitor -->|"JSON em /api/events (SSE)"| pagina["app.js"]
```

A entrada é única: o protocolo v1. O servidor não abre nenhum arquivo do pipeline; quem lê é o
agente, na máquina do pipeline. A saída também é única: **Go → JSON → JavaScript**. O servidor
não monta HTML da tela. O mesmo JSON alimenta a página, o histórico e os testes.

| Pasta | Responsabilidade |
| :--- | :--- |
| `cmd/voila` | Comandos e montagem das peças |
| `internal/config` | Leitura e validação do `voila.yaml` |
| `internal/daemon` | Serviço permanente: `start`, `stop` e `status` |
| `internal/host` | Carga dos núcleos e memória da máquina |
| `internal/protocol` | Tipos, validação e exemplos de referência do protocolo v1 |
| `internal/source` | Leitura do store, do log, da telemetria e do log do crew (só o agente usa) |
| `internal/agent` | `voila agent`: fila local, envio, reenvio e sinal de vida |
| `internal/monitor` | Estado dos pipelines montado pelos registros, e histórico |
| `internal/web` | Página embutida, rotas da página e rotas `/v1/` |

## 3. JSON

| Uso | Formato | Referência |
| :--- | :--- | :--- |
| Plano, respostas da API e histórico | JSON em UTF-8 | [RFC 8259](https://www.rfc-editor.org/rfc/rfc8259) |
| Log, lote de registros e fila do agente | JSON Lines: um objeto por linha | [jsonlines.org](https://jsonlines.org) |

- O RFC 8259 é norma da internet. O JSON Lines é convenção da comunidade; cada linha dele segue
  o RFC 8259.
- Em JSON Lines, cada linha termina em `\n`, inclusive a última: sem ele, o Voilà entende que
  a linha ainda está sendo gravada.
- Outros formatos (JSON5, JSONC, BSON) não são usados.
- Lista vazia deve sair como `[]`. Onde o Go ainda pode enviar `null`, o tipo na página diz
  isso (`LogLine[] | null`).
- O `app.js` descreve o JSON em JSDoc. `TestPageTypesMatchState` garante que ele tem os mesmos
  campos das structs do Go.
- O protocolo de entrada só cresce dentro da v1 (campo opcional, `KIND` novo). Mudança
  incompatível vai para `/v2/` e `PLAN_VERSION` 2, e a `/v1/` continua aceita por pelo menos
  uma versão menor. Os exemplos de `internal/protocol/testdata/v1/` valem para o servidor, o
  agente e o pacote `voilatargets`.

## 4. Página

- Sem etapa de build. Componentes Preact com signals, escritos com htm, em módulos ES nativos
  resolvidos pelo `importmap` do `index.html`. O estado chega por SSE em `/api/events`;
  `/api/state` fica para retratos e testes.
- `// @ts-check` no JavaScript. O verificador do TypeScript roda só no GitHub Actions e não gera
  arquivo.
- Texto vindo de fora entra como texto do Preact; HTML pronto (`dangerouslySetInnerHTML`) só
  para ícones embutidos e para o realce de sintaxe.
- Cada componente redesenha só quando o signal que ele lê muda, para a tela não piscar.
- Caminhos relativos (`api/state`), para funcionar atrás do proxy do RStudio Server.

### Quando incluir outra biblioteca

Outra biblioteca JavaScript pode entrar quando atende a **todos** os itens:

1. Reduz o custo de manter e evoluir, ou deixa a tela mais eficiente; o PR mostra a comparação.
2. Recebe o mesmo JSON; não cria um segundo caminho.
3. Funciona sem internet e sem etapa de build, embutido em `internal/web/assets/vendor/`, com
   versão e licença.
4. É estável e mantido.
5. Mantém o visual aprovado.

Ser popular não é motivo.

## 5. Robustez

Nenhum programa é imune a falhas. O Voilà deve continuar no ar, mostrar o problema e se
recuperar sozinho.

| Falha | Comportamento |
| :--- | :--- |
| Sem plano | Mostra a tela de espera e troca quando o plano chegar |
| Plano ou lote inválido | Recusa com `400` e a linha que falhou; o estado não muda |
| Plano ou lote repetido | Não muda o estado |
| Lote que pula um `SEQ` | Recusa com `409` e o próximo `SEQ` esperado; o agente reenvia dali |
| Servidor reiniciado | O agente recebe `404`, repete o plano e reenvia a fila desde o `SEQ` 1 |
| Servidor fora do ar | O agente guarda na fila e tenta de novo, com espera crescente até 30 s |
| Agente, rede ou máquina do pipeline caídos | Sem registros por 60 s, o pipeline aparece interrompido; volta quando os registros voltam |
| Outro agente assume o mesmo store | O anterior percebe pelo `spool.id` e sai, sem gravar mais na fila |
| Fonte com erro de leitura no agente | Só ela fica para a próxima leitura; as outras seguem. Avisa uma vez no log do agente |
| Linha do log que não é um objeto JSON | O agente ignora a linha e avisa uma vez |
| Parquet corrompido | O agente não envia a prévia; o resto segue |
| Pânico em uma etapa do ciclo | Registra no log e segue no próximo ciclo |
| Servidor sem resposta | A página mostra "SEM CONEXÃO" e volta sozinha |

- Arquivo é gravado com nome temporário e renomeado, para ninguém ler metade.
- Toda falha tratada tem teste. Correção de defeito começa por um teste que o reproduz, quando
  for possível.

## 6. Isolamento de mudanças

Regras para que um recurso novo não afete os outros. O Go já segue todas; a página
passa a seguir as regras 1 e 2 com os componentes da 1.0.0.

1. **Falha fica onde nasceu.** No Go, cada fonte é lida em separado: no agente, erro em uma não
   impede as outras; no servidor, a medida da máquina e o histórico mantêm o último valor
   (`keep`, em `internal/monitor/keep.go`). Na página, cada
   painel é um componente com limite de erro próprio: se falhar, só ele mostra o aviso.
2. **Painel não depende de painel.** Cada um lê só o estado de que precisa.
3. **JSON só cresce.** Campo novo é opcional; campo existente não muda de nome, tipo, unidade ou
   significado. Histórico antigo continua abrindo.
4. **Valor sem cálculo possível fica ausente.** Divisão por zero, `NaN` e infinito nunca chegam
   ao JSON: um único valor desses invalida o estado inteiro.
5. **Recurso novo vem com testes** do caso normal, do dado ausente e do dado inválido. Os
   cenários existentes devem continuar iguais.

### Bibliotecas atrás de um arquivo próprio

Cada biblioteca externa é usada em um único arquivo do projeto, que a traduz para funções e
tipos do Voilà. O resto do código não sabe qual biblioteca está por trás; trocá-la muda só esse
arquivo.

| Biblioteca | Arquivo | Situação |
| :--- | :--- | :--- |
| parquet-go | `internal/source/object.go` | Isolada |
| yaml | `internal/config/config.go` | Isolada |
| highlight.js | `syntax.js` | Isolada |
| htm | `html.js` | Isolada |

- O arquivo expõe só o que o projeto usa, com nomes do projeto, e nunca devolve um tipo da
  biblioteca. Tem teste próprio, que serve para conferir uma troca.
- Sem opção, configuração ou segunda implementação "para o futuro".
- Não se aplica à biblioteca padrão do Go, às funções do navegador nem ao Preact e ao signals:
  eles são a base do código, e escondê-los criaria um framework próprio para manter.
- O htm fica enquanto estiver estável. Sai se for arquivado, tiver falha de segurança sem
  correção ou deixar de funcionar com o Preact. Cálculo fica fora do HTML, em função com tipos,
  porque o verificador não enxerga dentro do htm.

## 7. Código Go

- Guias: [Effective Go](https://go.dev/doc/effective_go),
  [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments) e
  [Google Go Style Guide](https://google.github.io/styleguide/go/), nesta ordem.
- Biblioteca padrão primeiro. Dependência nova precisa de justificativa e aceite, e vai para
  `vendor/`.
- Erro devolvido com contexto (`fmt.Errorf("...: %w", err)`) e tratado uma única vez.
- Log com `log/slog`.
- Identificadores em inglês. Documentos, commits e textos da tela em português.

## 8. Verificação

Todo PR passa pelo `ci.yml`: tipos da página, `golangci-lint`, `go vet`, `go test -race` e
`govulncheck`. Mudança na página também compara a tela, antes e depois, nos cenários concluído,
erro, cancelado e pulado.
