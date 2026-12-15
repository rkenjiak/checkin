#!/usr/bin/env bash
# Atalhos do gitflow. Uso (pelo Makefile):
#   make release versao=0.2.0   # develop → release/0.2.0, carimba o CHANGELOG, abre PR para main
#   make hotfix  versao=0.1.1   # main → hotfix/0.1.1 (faça a correção e anote no CHANGELOG)
#   make hotfix-finalizar       # carimba o CHANGELOG do hotfix e abre PR para main
#
# Depois do merge na main, o workflow .github/workflows/release.yml cria a tag
# vX.Y.Z, publica o GitHub Release e leva a main de volta para a develop.
set -euo pipefail

erro() { echo "erro: $*" >&2; exit 1; }

exigir_limpo() {
  git diff --quiet && git diff --cached --quiet || erro "há mudanças não commitadas"
}

validar_versao() {
  [[ "${1:-}" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] \
    || erro "versão inválida '${1:-}': use x.y.z (sem o v)"
  if git rev-parse -q --verify "refs/tags/v$1" >/dev/null; then
    erro "a tag v$1 já existe"
  fi
}

atualizar() { # atualizar <branch>
  git fetch -q origin
  git switch -q "$1"
  git merge -q --ff-only "origin/$1" || erro "$1 local divergiu de origin/$1"
}

carimbar_e_abrir_pr() { # carimbar_e_abrir_pr <versao> <tipo>
  local versao=$1 tipo=$2
  go run ./tools/changelog lancar "$versao"
  git add CHANGELOG.md
  git commit -q -m "chore(release): v$versao"
  git push -q -u origin HEAD
  local notas; notas=$(mktemp)
  go run ./tools/changelog notas "$versao" > "$notas"
  gh pr create --base main --head "$(git branch --show-current)" \
    --title "$tipo v$versao" --body-file "$notas"
  rm -f "$notas"
  echo
  echo "Próximo passo: revise o PR e faça o merge com MERGE COMMIT (não squash)."
}

cmd=${1:-}
case "$cmd" in
  release)
    versao=${2:-}; validar_versao "$versao"; exigir_limpo
    atualizar develop
    git switch -q -c "release/$versao"
    carimbar_e_abrir_pr "$versao" "Release"
    ;;
  hotfix)
    versao=${2:-}; validar_versao "$versao"; exigir_limpo
    atualizar main
    git switch -q -c "hotfix/$versao"
    git push -q -u origin HEAD
    echo "Branch hotfix/$versao criada a partir da main."
    echo "Corrija, registre em [Não lançado] → Corrigido no CHANGELOG e rode: make hotfix-finalizar"
    ;;
  hotfix-finalizar)
    exigir_limpo
    branch=$(git branch --show-current)
    [[ "$branch" == hotfix/* ]] || erro "rode a partir de uma branch hotfix/x.y.z (atual: $branch)"
    versao=${branch#hotfix/}; validar_versao "$versao"
    carimbar_e_abrir_pr "$versao" "Hotfix"
    ;;
  *)
    erro "uso: $0 release <x.y.z> | hotfix <x.y.z> | hotfix-finalizar"
    ;;
esac
