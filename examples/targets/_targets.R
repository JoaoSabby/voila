# Pacotes e funcoes do projeto de teste
library(targets)
source(file.path(dirname(tar_path_script()), "_Setup.R"))

# Opcoes do targets: resultados em parquet, parada no primeiro erro e paralelismo pelo crew
# entre os nos independentes, com os workers definidos pela RunTestPipeline
tar_option_set(
  packages = c("autometric", "cli", "dplyr", "jsonlite", "logger", "lubridate",
               "purrr", "stringr", "targets", "tibble", "tidyr"),
  format = "parquet",
  error = "stop",
  memory = "transient",
  storage = "worker",
  retrieval = "worker",
  controller = crew_controller_local(
    name = "voila_test",
    workers = as.integer(Sys.getenv("VOILA_TEST_WORKERS", "3")),
    seconds_idle = 30L
  )
)

# Pipeline de teste de uma unidade, com store proprio
BuildPipeline()

####
## Fim
#
