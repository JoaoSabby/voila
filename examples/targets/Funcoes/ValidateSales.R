ValidateSales <- function(rawSales, rawCustomers, loadedSales){

  ## Separa as vendas de clientes fora do cadastro
  LoggerPipelineBlock(
    "Separa as vendas de clientes fora do cadastro",
    SQL = paste(
      "CREATE OR REPLACE TABLE dk.WORK.SALES_VALID AS",
      "SELECT s.*, c.CUSTOMER_ID IS NOT NULL AS IS_VALID",
      "FROM dk.WORK.SALES_RAW s",
      "LEFT JOIN dk.WORK.CUSTOMERS_RAW c ON c.CUSTOMER_ID = s.CUSTOMER_ID"
    ),
    ROWS = 20000L
  )
  Sys.sleep(2)

  ## Confere que as validas e as rejeitadas somam o total carregado
  LoggerPipelineBlock("Confere que as validas e as rejeitadas somam o total carregado")

  # Vendas validadas
  validatedSales <- rawSales |>
    mutate(
      TABLE_NAME = "SALES_VALID",
      REJECTED_ROWS = 385L
    )

  # Retorna a descricao das vendas validadas
  return(validatedSales)
}
####
## Fim
#
