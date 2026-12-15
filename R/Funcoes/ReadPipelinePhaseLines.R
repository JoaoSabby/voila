ReadPipelinePhaseLines <- function(){

  ## Localiza os arquivos das fases na pasta Funcoes do projeto do _targets.R
  phaseFiles <- list.files(
    path = file.path(dirname(tar_path_script()), "Funcoes"),
    pattern = "^BuildPipeline[A-Z][A-Za-z]*[.]R$",
    full.names = TRUE
  )

  ## Le as linhas de cada fase, com a fase tirada do nome do arquivo e a etapa do ultimo
  ## comentario "## <Etapa>:" anterior a linha
  phaseLines <- map(
    .x = phaseFiles,
    .f = function(phaseFile){
      tibble(
        PHASE = str_remove_all(basename(phaseFile), "^BuildPipeline|[.]R$"),
        LINE_TEXT = readLines(phaseFile, warn = FALSE)
      ) |>
        mutate(STAGE = str_match(LINE_TEXT, "^\\s*## ([A-Za-z ]+):")[, 2L]) |>
        fill(STAGE)
    }
  ) |>
    list_rbind()

  # Retorna as linhas das fases
  return(phaseLines)
}
####
## Fim
#
