#!/usr/bin/env bash
# Teste do Voila no conteiner: sobe o voila como servico, roda os cenarios do pipeline em
# sequencia e mantem o voila no ar para consulta do historico.
set -euo pipefail

v_path_app="/app"
v_path_stores="/stores"

mkdir -p "${v_path_stores}" /voila/history
voila start -config "${v_path_app}/voila.yaml"
Rscript "${v_path_app}/_Main.R" "${v_path_stores}"
echo "Cenarios concluidos. O Voila segue em http://127.0.0.1:8765 (Ctrl+C encerra)."
tail -f /voila/voila.log
