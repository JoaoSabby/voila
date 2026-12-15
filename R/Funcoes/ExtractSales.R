ExtractSales <- function(sourceFile, sourceHash){

  ## Le as vendas do arquivo de origem no motor de processamento
  LoggerPipelineBlock(
    "Le as vendas do arquivo de origem no motor de processamento",
    SQL = paste(
      "CREATE OR REPLACE TABLE dk.WORK.SALES_RAW AS",
      "SELECT * FROM read_csv('/data/vendas/sales.csv', delim = ';', header = true)"
    ),
    ROWS = 20000L
  )
  Sys.sleep(2)

  # Vendas lidas
  rawSales <- sourceFile |>
    mutate(TABLE_NAME = "SALES_RAW")

  # Retorna a descricao das vendas lidas
  return(rawSales)
}
####
## Fim
#
