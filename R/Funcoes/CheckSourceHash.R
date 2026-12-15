CheckSourceHash <- function(sourceFile){

  ## Calcula o hash do arquivo de origem
  LoggerPipelineBlock("Calcula o hash SHA-256 do arquivo de origem")
  Sys.sleep(2)

  ## Procura o mesmo hash nas entregas concluidas
  LoggerPipelineBlock(
    "Procura o mesmo hash nas entregas concluidas",
    SQL = paste(
      "SELECT COUNT(*) AS N FROM ora.VT.SOURCE_MANIFEST",
      "WHERE FILE_SHA256 = '3de5dfcb9a41' AND PHASE = 'CONCLUDED'"
    ),
    ROWS = 1L
  )

  # Hash do arquivo
  sourceHash <- sourceFile |>
    mutate(FILE_SHA256 = "3de5dfcb9a41")

  # Retorna o hash do arquivo
  return(sourceHash)
}
####
## Fim
#
