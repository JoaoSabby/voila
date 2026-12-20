# Pacotes e funcoes do projeto de teste
library(targets)
source(file.path(dirname(tar_path_script()), "_Setup.R"))

# Opcoes do targets: resultados em parquet, parada no primeiro erro e paralelismo pelo crew
# entre os nos independentes, com os workers definidos pela RunTestPipeline. O crew grava a
# saida de cada worker e a telemetria do autometric nas pastas que o voilatargets entrega ao
# agente do Voila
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
    seconds_idle = 30L,
    options_local = crew_options_local(log_directory = Sys.getenv("VOILA_TEST_CREW_LOG")),
    options_metrics = crew_options_metrics(
      path = Sys.getenv("VOILA_TEST_TELEMETRY"),
      seconds_interval = 1
    )
  )
)

# Pipeline de teste de uma unidade, com store proprio
BuildPipeline()

####
## Fim
#
