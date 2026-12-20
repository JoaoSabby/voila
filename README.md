<p align="center"><img src="docs/marca.png" alt="Voilà" width="311"></p>

**Voilà** é uma ferramenta de monitoramento de pipelines em grafo acíclico dirigido (DAG),
escrita em Go. Ela acompanha, em uma página web, cada operação de um pipeline enquanto ele
roda: o que está executando, o que já terminou, o que falhou, o que foi pulado e o que vem a
seguir, com o consumo de CPU e de memória de cada passo e o log de cada bloco.

O Voilà não depende da linguagem que executa o pipeline. Ele lê arquivos: o store do
[`targets`](https://docs.ropensci.org/targets/) do R diretamente, ou um contrato neutro em
JSON Lines que qualquer outra ferramenta pode gravar. Um binário único serve a página, sem R,
Node ou banco de dados rodando para alimentá-la.

As versões seguem o Versionamento Semântico e saem em
[Releases](https://github.com/JoaoSabby/voila/releases), com as mudanças no
[CHANGELOG.md](CHANGELOG.md). Como contribuir está em [CONTRIBUTING.md](CONTRIBUTING.md).

## Sobre o nome

O nome vem de [*Voilà*](https://www.lyrics.com/sublyric/163382/Barbara+Pravi/Voil%C3%A0),
canção de [Barbara Pravi](https://pt.wikipedia.org/wiki/Barbara_Pravi) que representou a França
no [Festival Eurovisão da Canção de 2021](https://pt.wikipedia.org/wiki/Festival_Eurovis%C3%A3o_da_Can%C3%A7%C3%A3o_2021).
A inspiração é a interpretação da jovem cantora neerlandesa
[Emma Kok](https://en.wikipedia.org/wiki/Emma_Kok), que cantou *Voilà* ao lado de
[André Rieu](https://pt.wikipedia.org/wiki/Andr%C3%A9_Rieu) e da
[Johann Strauss Orchestra](https://pt.wikipedia.org/wiki/Johann_Strauss_Orchestra), no
[concerto de verão de 2023](https://www.andrerieu.com/love-is-all-around) na
[praça Vrijthof](https://en.wikipedia.org/wiki/Vrijthof), em
[Maastricht](https://pt.wikipedia.org/wiki/Maastricht). Uma voz em que ninguém mais acreditava
cresce até tomar a praça inteira: é o que se espera de um monitor, que mostre, com clareza e no
momento certo, o trabalho acontecendo. *Voilà*: eis aqui.

## Telas

Pipeline em execução: a operação ativa em destaque, as vagas de execução paralela (workers),
os núcleos físicos da máquina, a trilha das fases e o log ao vivo.

![Pipeline em execução](docs/telas/1_execucao.png)

Falha: a operação que interrompeu o pipeline, a mensagem de erro e o que deixou de rodar.

![Pipeline com erro](docs/telas/2_erro.png)

Operação cancelada pelo próprio pipeline: o pipeline conclui sem carga e o motivo aparece no
painel.

![Pipeline concluído sem carga](docs/telas/3_cancelada.png)

Reexecução em que só uma operação estava desatualizada: as demais aparecem como puladas, em
cor própria.

![Operações puladas](docs/telas/4_pulada.png)

Detalhe de uma operação: tempo, pico de memória, CPU ao longo da execução, dependências e o
retorno gravado pelo nó.

![Detalhe da operação](docs/telas/5_detalhe.png)

Log com abas (tudo, blocos, SQL e erros) e o SQL aberto com realce de sintaxe.

![Log com SQL](docs/telas/6_log_sql.png)

Histórico dos pipelines processados, guardado fora do store.

![Pipelines processados](docs/telas/7_processados.png)

Sem pipeline em execução, a página mostra a tela de espera e o histórico.

![Tela de espera](docs/telas/8_espera.png)

## Como funciona

1. O serviço sobe uma vez, com o `voila.yaml`, e fica no ar.
2. O `voila.yaml` diz qual arquivo de plano acompanhar, onde guardar o histórico e o log e
   em que endereço servir a página.
3. Sem pipeline em execução, a página mostra a tela de espera e o histórico.
4. A primeira operação do pipeline grava o plano no arquivo `voila_pipeline_plan_file`, com
   nome temporário e depois renomeado. O Voilà percebe o plano novo (inotify e conferência a
   cada 2 segundos) e passa a acompanhar o pipeline do store indicado em `STORE`.
5. Um pipeline por vez é acompanhado: quando vários rodam em sequência (uma tabela depois da
   outra, por exemplo), cada plano gravado substitui o anterior na tela. O campo `RUN` agrupa os pipelines
   de uma mesma execução.
6. O pipeline termina quando todas as operações chegam a um estado final. Se o processo morre
   ou fica 30 minutos sem atividade, ele é marcado como interrompido.
7. Ao terminar, o Voilà grava um retrato em `<voila_historical_dir>/<RUN>/<PIPELINE>_<DETAIL>.json`, fora
   do store, para que o histórico sobreviva à limpeza do store.
8. O serviço volta a esperar o próximo plano e só para com `voila stop`.

O Voilà roda na mesma máquina do pipeline e com o mesmo fuso horário (`TZ`). Ele confere em
`/proc` se o processo do pipeline está vivo, e um processo de outra máquina parece encerrado.
O `LOG_TIME` sem fuso é lido na hora local, e um fuso diferente desloca os tempos da tela.

## Instalação

Cada release traz o binário do Linux (x86-64) já compilado, com a versão gravada, e o
SHA-256 para conferência:

```bash
tar -xzf voila-0.1.0-linux-amd64.tar.gz
./voila version
```

O binário da release exige processador com AVX-512 (Intel Xeon Skylake-SP ou mais novo).

Para compilar, o repositório traz as dependências em `vendor/`, e a compilação não precisa de acesso à
internet (sem a gravação da versão, `voila version` mostra `dev`):

```bash
go build -o voila ./cmd/voila
```

O resultado é um binário único, com a página, as fontes e os scripts embutidos.

## Uso

```bash
voila start -config voila.yaml   # sobe o servico em segundo plano
voila status -config voila.yaml  # informa se o servico esta no ar
voila stop -config voila.yaml    # encerra o servico
voila serve -config voila.yaml   # roda em primeiro plano (padrao sem comando)
voila version
```

Sem `-config`, o Voilà procura `voila.yaml` na pasta atual. A página fica em
`http://<host>:<port>`. Para abrir de outra máquina, use um túnel SSH
(`ssh -L 8765:127.0.0.1:8765 servidor`) em vez de expor a porta.
A página usa módulos ES com `importmap` e exige navegador atual (Chrome, Edge ou Firefox de 2023
em diante).

### voila.yaml

```yaml
# Arquivo json com o plano de execucao do pipeline
voila_pipeline_plan_file: /dados/voila/voila_pipeline_plan.json

# Pasta do historico, fora dos stores
voila_historical_dir: /dados/voila/historical

# Pasta para log do voila
voila_log_file: /dados/voila/log

# Endereco da pagina (padrao: 127.0.0.1)
host: 127.0.0.1

# Porta da pagina (padrao: 8765)
port: 8765

# Quantas execucoes (RUN) o historico guarda; 0 guarda todas (padrao: 50)
voila_history_runs: 50
```

As três primeiras chaves são obrigatórias. Ao gravar um retrato, o Voilà apaga as pastas de
execução mais antigas do histórico além das `voila_history_runs` gravadas por último. A pasta de log recebe `voila.log` e `voila.pid`. Caminhos relativos são lidos a partir da pasta do
`voila.yaml`.

### Plano do pipeline

O plano descreve o pipeline: identificação, serviços exibidos no cabeçalho, onde ler cada
fonte e os passos com fase, etapa e dependências. Ele é gravado no arquivo
`voila_pipeline_plan_file`, e `STORE` diz onde está o store do pipeline.

```json
{
  "PLAN_VERSION": 1,
  "RUN": "20261215T073451",
  "PROCESS": "VoilaTest",
  "PIPELINE": "vendas",
  "DETAIL": "2026-12-01",
  "STORE": "/stores/vendas/20261201",
  "WORKERS": 3,
  "SERVICES": [
    { "NAME": "Oracle", "VERSION": "19.32 EE", "KIND": "db", "STATE": "ativo" },
    { "NAME": "DuckDB", "VERSION": "2.0.1", "KIND": "engine", "STATE": "ativo" },
    { "NAME": "Valkey", "VERSION": "9.2.2", "KIND": "kv", "STATE": "ativo" }
  ],
  "SOURCES": {
    "ADAPTER": "targets",
    "LOGGER": "logger/pipeline.log",
    "TELEMETRY": "telemetry"
  },
  "STEPS": [
    { "STEP": "pipelinePlan", "OPERATION": "WritePipelinePlan",
      "PHASE": "Verification", "STAGE": "Planning", "DEPENDS": [] },
    { "STEP": "sourceFile", "OPERATION": "CheckSourceFile",
      "PHASE": "Verification", "STAGE": "Checking", "DEPENDS": [] },
    { "STEP": "sourceHash", "OPERATION": "CheckSourceHash",
      "PHASE": "Verification", "STAGE": "Checking", "DEPENDS": ["sourceFile"] },
    { "STEP": "rawSales", "OPERATION": "ExtractSales",
      "PHASE": "Extraction", "STAGE": "Extracting", "DEPENDS": ["sourceFile", "sourceHash"] }
  ]
}
```

A hierarquia exibida é **Process > Phase > Stage > Operation > Block**: o processo e o
pipeline vêm do plano, fase, etapa e operação vêm de cada passo, e os blocos vêm do log.
`KIND` escolhe o ícone do serviço (`db`, `engine` ou `kv`).

### Fontes lidas

| Fonte | Caminho no store | Uso |
| :--- | :--- | :--- |
| Progresso (`targets`) | `meta/progress` | estado de cada passo |
| Metadados (`targets`) | `meta/meta` | tempo, tamanho, formato e erro de cada passo |
| Processo (`targets`) | `meta/process` | processo vivo ou interrompido |
| Retorno do nó (`targets`) | `objects/<passo>` | primeiras linhas do retorno em Parquet |
| Eventos (outras ferramentas) | `SOURCES.EVENTS` (padrão `events.jsonl`) | estado de cada passo |
| Log | `SOURCES.LOGGER` | blocos, SQL, avisos e erros |
| Telemetria | `SOURCES.TELEMETRY` | CPU e memória de cada passo, por segundo |

Os eventos e o log usam o formato [JSON Lines](https://jsonlines.org): texto em UTF-8, um
objeto JSON por linha ([RFC 8259](https://www.rfc-editor.org/rfc/rfc8259)) e `\n` ao fim de
cada linha, inclusive da última. JSON formatado em várias linhas ou lista `[...]` não é aceito.
O plano é um documento JSON comum, não JSON Lines.

Com `"ADAPTER": "events"`, o pipeline grava uma linha por mudança de estado:

```json
{"TIME": "2026-12-15 07:35:05", "STEP": "rawSales", "STATE": "completed", "SECONDS": 2.1, "ERROR": ""}
```

`STATE` aceita `dispatched`, `completed`, `skipped`, `canceled` e `errored`; a última linha
de cada passo vale.

O log tem uma linha por bloco. Linha que não é um objeto JSON é ignorada, com aviso no log do
Voilà. Campos comuns: `LOG_TIME`, `LOG_LEVEL`, `PHASE`,
`STAGE`, `OPERATION` e `BLOCK`. Uma linha com `SQL` aparece na aba SQL (com `ROWS`, quando
houver); `LOG_LEVEL` igual a `ERROR` aparece na aba de erros, com `ERROR_MESSAGE`; `WARN`
aparece como aviso.

```json
{"LOG_TIME": "2026-12-15 07:35:05", "LOG_LEVEL": "INFO", "PHASE": "Preparation", "STAGE": "Validating", "OPERATION": "ValidateSales", "BLOCK": "Marca as vendas sem cliente", "SQL": "CREATE OR REPLACE TABLE ...", "ROWS": 20000}
```

A telemetria segue o formato do pacote `autometric` do R: um arquivo por passo em
`<TELEMETRY>/<passo>_<AAAAMMDDTHHMMSS>.log`. Sem telemetria, os gráficos ficam vazios e o
restante funciona.

### Atalhos da página

| Parâmetro | Efeito |
| :--- | :--- |
| `?detalhe=<operação>` | abre o detalhe da operação |
| `?foco=<operação>` | destaca a operação e suas dependências |
| `?aba=blk\|sql\|err` | abre o log na aba indicada |
| `?abrir=<operação>` | abre a última linha do log da operação |
| `?var=claro,compacto,trilha` | variações de tema e de densidade |

## Teste com Docker

A pasta [`examples/targets/`](examples/targets) traz um pipeline `targets` feito só para testar o Voilà. Ele segue a
hierarquia Process > Phase > Stage > Operation > Block, com cinco fases, e roda quatro
cenários em sequência:

| Pipeline | Cenário |
| :--- | :--- |
| `vendas` | conclui todas as operações |
| `clientes` | falha na publicação |
| `estoque` | a última operação se cancela e o pipeline conclui sem carga |
| `precos` | reexecução com uma operação desatualizada e as demais puladas |

Cada operação espera 2 segundos e registra blocos, SQL, avisos e erros no log. O plano
declara Oracle, DuckDB e Valkey para o cabeçalho, mas nenhum deles é instalado ou usado.

A imagem usa Oracle Linux 10 e o R 4.6.2:

```bash
docker build -f examples/targets/Dockerfile -t voila-teste .
docker run --rm -p 8765:8765 voila-teste
```

Abra `http://127.0.0.1:8765` e acompanhe os quatro pipelines. Ao fim, o histórico fica
disponível no botão **Processados**.

## Licença

Código sob a licença indicada em [LICENSE](LICENSE). As fontes IBM Plex são distribuídas sob a
SIL Open Font License 1.1 ([OFL.txt](internal/web/assets/vendor/fonts/OFL.txt)) e o
highlight.js sob a licença BSD-3-Clause
([highlight.LICENSE](internal/web/assets/vendor/highlight.LICENSE)). Preact, Preact Signals e htm
são distribuídos sob a licença MIT ([preact](internal/web/assets/vendor/preact/LICENSE),
[signals](internal/web/assets/vendor/signals/LICENSE), [htm](internal/web/assets/vendor/htm/LICENSE)).
