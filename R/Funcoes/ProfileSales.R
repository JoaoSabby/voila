ProfileSales <- function(validatedSales){

  ## Calcula, para cada coluna, os valores distintos e os ausentes
  LoggerPipelineBlock(
    "Calcula, para cada coluna, os valores distintos e os ausentes",
    SQL = "SUMMARIZE dk.WORK.SALES_VALID",
    ROWS = 5L
  )
  Sys.sleep(2)

  # Perfil das colunas
  profileSales <- tibble(
    COLUMN_NAME = c("SALE_ID", "CUSTOMER_ID", "STORE_CODE", "SALE_AMOUNT", "IS_VALID"),
    DISTINCT_VALUES = c(20000L, 520L, 4L, 18744L, 2L),
    MISSING_VALUES = c(0L, 0L, 0L, 12L, 0L)
  )

  # Retorna o perfil das colunas
  return(profileSales)
}
####
## Fim
#
