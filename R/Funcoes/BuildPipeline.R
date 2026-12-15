BuildPipeline <- function(){

  ## Junta as fases na ordem do processo
  pipeline <- list(
    # Grava o plano do monitor e confere o arquivo de origem
    BuildPipelineVerification(),
    # Extrai e carrega vendas e clientes
    BuildPipelineExtraction(),
    # Valida, enriquece e perfila as vendas
    BuildPipelinePreparation(),
    # Publica as vendas e o perfil
    BuildPipelineIntegration(),
    # Apaga os arquivos de trabalho
    BuildPipelineConclusion()
  )

  ## Envolve a funcao de cada no com o registro de erro no log e a telemetria
  pipeline <- tar_hook_outer(
    targets = pipeline,
    hook = HookOuterOperation(.x)
  )

  ## Prepara o processo do worker antes de cada no
  pipeline <- tar_hook_before(
    targets = pipeline,
    hook = HookBeforeOperation()
  )

  # Retorna o pipeline completo para o _targets.R
  return(pipeline)
}
####
## Fim
#
