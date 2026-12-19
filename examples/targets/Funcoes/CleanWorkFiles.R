CleanWorkFiles <- function(publishedSales, publishedProfile){

  ## Area de trabalho ja limpa cancela o no; no cenario cancel ela ja esta limpa

  # Area de trabalho ja limpa
  isAlreadyClean <- Sys.getenv("VOILA_TEST_SCENARIO") == "cancel"

  # Cancela o no
  if(isAlreadyClean){
    LoggerPipelineBlock("Area de trabalho ja estava limpa: nada a remover")
    tar_cancel(isAlreadyClean)
  }

  ## Apaga as tabelas de trabalho da unidade
  LoggerPipelineBlock(
    "Apaga as tabelas de trabalho da unidade",
    SQL = "DROP SCHEMA IF EXISTS dk.WORK CASCADE",
    ROWS = 0L
  )
  Sys.sleep(2)

  # Tabelas removidas
  cleanedWork <- tibble(REMOVED_SCHEMA = "dk.WORK")

  # Retorna o schema removido
  return(cleanedWork)
}
####
## Fim
#
