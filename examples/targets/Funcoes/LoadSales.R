LoadSales <- function(rawSales){

  ## Grava a contagem de vendas por loja na tabela de trabalho
  LoggerPipelineBlock(
    "Grava a contagem de vendas por loja na tabela de trabalho",
    TABLE_NAME = "dk.WORK.SALES_BY_STORE",
    TRUNCATE = TRUE,
    ROWS = 4L
  )
  Sys.sleep(2)

  # Contagem gravada
  loadedSales <- rawSales |>
    mutate(TABLE_NAME = "SALES_BY_STORE")

  # Retorna a descricao da contagem
  return(loadedSales)
}
####
## Fim
#
