ExtractCustomers <- function(sourceFile, sourceHash){

  ## Le os clientes do arquivo de origem
  LoggerPipelineBlock("Le os clientes do arquivo de origem")
  Sys.sleep(2)

  ## Registra os clientes sem segmento, que seguem com o segmento padrao
  LoggerPipelineBlock(
    "Clientes sem segmento seguem com o segmento padrao",
    ROWS = 3L,
    logLevel = WARN
  )

  # Clientes lidos
  rawCustomers <- sourceFile |>
    mutate(
      TABLE_NAME = "CUSTOMERS_RAW",
      FILE_ROWS = 500L
    )

  # Retorna a descricao dos clientes lidos
  return(rawCustomers)
}
####
## Fim
#
