# Pacotes do pipeline de teste, binarios do P3M para o Oracle Linux 10 (compativel com
# RHEL 10); o P3M so entrega binario quando o agente informa a versao do R

# Repositorio e agente
options(
  repos = c(CRAN = "https://p3m.dev/cran/__linux__/rhel10/latest"),
  HTTPUserAgent = paste0(
    "R/", getRversion(), " R (", getRversion(), " ", R.version$platform, " ",
    R.version$arch, " ", R.version$os, ")"
  )
)

# Instalacao
install.packages(c(
  "arrow", "autometric", "cli", "crew", "dplyr", "jsonlite", "logger", "lubridate", "pacman",
  "purrr", "stringr", "tarchetypes", "targets", "tibble", "tidyr", "withr",
  # Dependencias do voilatargets, instalado depois com o codigo Go deste repositorio
  "callr", "curl", "processx", "rlang", "S7", "uuid"
))

# Confere que todos carregam
invisible(lapply(
  X = c("arrow", "autometric", "crew", "logger", "pacman", "tarchetypes", "targets"),
  FUN = library,
  character.only = TRUE
))

####
## Fim
#
