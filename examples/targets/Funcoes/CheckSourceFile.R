CheckSourceFile <- function(){

  ## Confere o arquivo de origem da unidade
  LoggerPipelineBlock("Confere o arquivo de origem da unidade")
  Sys.sleep(2)

  ## Conta as entregas do arquivo no cadastro de origem
  LoggerPipelineBlock(
    "Conta as entregas do arquivo no cadastro de origem",
    SQL = paste(
      "SELECT COUNT(*) AS N FROM ora.VT.SOURCE_FILE",
      "WHERE PIPELINE = 'vendas' AND DATA_REFERENCIA = DATE '2026-12-01'"
    ),
    ROWS = 1L
  )

  # Descricao do arquivo de origem
  sourceFile <- tibble(
    PIPELINE = Sys.getenv("VOILA_TEST_PIPELINE"),
    FILE_NAME = "vendas.zip",
    FILE_ROWS = 20000L
  )

  # Retorna a descricao do arquivo
  return(sourceFile)
}
####
## Fim
#
