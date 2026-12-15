# Pacotes do pipeline de teste do Voila e funcoes da pasta Funcoes
pacman::p_load(
  autometric, cli, crew, dplyr, jsonlite, logger, lubridate, purrr, stringr, tarchetypes,
  targets, tibble, tidyr, withr,
  install = FALSE
)

# Funcoes do projeto, uma por arquivo
tar_source(file.path(dirname(tar_path_script()), "Funcoes"))

####
## Fim
#
