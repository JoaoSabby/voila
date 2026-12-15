# Execucao dos cenarios de teste do Voila, em sequencia, como uma task de varias unidades.
# Rodar na pasta R: Rscript _Main.R <raiz dos stores>

# Pacotes e funcoes do projeto
library(targets)
tar_config_set(script = file.path(getwd(), "_targets.R"))
source("_Setup.R")

# Raiz dos stores, a mesma do root do voila.yaml
storeRoot <- commandArgs(trailingOnly = TRUE)[1L]

# Identificador da execucao, que agrupa as unidades no historico do Voila
testRun <- str_remove_all(format_ISO8601(Sys.time()), "[-:]")

# Cenarios: unidade concluida, unidade com erro, unidade cancelada na limpeza e unidade
# reexecutada com passos pulados
testScenarios <- tribble(
  ~testPipeline, ~testScenario,
  "vendas", "success",
  "clientes", "error",
  "estoque", "cancel",
  "precos", "skip"
)

# Executa as unidades em sequencia
walk2(
  .x = testScenarios$testPipeline,
  .y = testScenarios$testScenario,
  .f = function(testPipeline, testScenario){
    RunTestPipeline(
      storeRoot = storeRoot,
      testRun = testRun,
      testPipeline = testPipeline,
      testScenario = testScenario
    )
  }
)

####
## Fim
#
