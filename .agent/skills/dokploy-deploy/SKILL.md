---
name: dokploy-deploy
description: Fluxo agêntico completo para commit em branch, configuração de ambiente, DNS no Cloudflare, SSL, deploy Docker/Docker Compose no Dokploy e webhook automático no GitHub usando wst-dokploy-mcp.
---

# Agente de Deploy (GitHub + Cloudflare + Dokploy)

Sempre que o usuário pedir o deploy de uma aplicação informando **domínio/subdomínio** e **branch**, siga este fluxo:

## 1. Commit e Push na Branch Alvo
Antes de acionar o deploy, garanta que o código mais recente está na branch informada (padrão: `main`):
```bash
git status
git add .
git commit -m "chore: prepare deploy" # apenas se houver alterações pendentes
git push origin <branch>
```

## 2. Orquestração via MCP (`wst-dokploy-mcp`)
Use a tool `deploy_application` como porta de entrada única. Ela executa automaticamente:
- Busca ou criação do projeto no Dokploy (`project_id` ou `project_name`)
- Criação do serviço **Docker** (`app_type: "docker"`) ou **Docker Compose** (`app_type: "compose"`)
- Vinculação do repositório GitHub (`owner`, `repo`) e da `branch` informada
- Configuração das variáveis de ambiente (`env` no formato `CHAVE=VALOR` separado por quebra de linha)
- Criação/atualização do registro DNS `A` no Cloudflare (`subdomain`)
- Emissão de certificado SSL Let's Encrypt no Dokploy
- Configuração automática do **Webhook no GitHub** (`setup_webhook: true`, evento `push`) apontando para a URL de deploy do Dokploy, garantindo que qualquer atualização futura na branch dispare um novo deploy
- Disparo do deploy inicial (`deploy: true`)

### Exemplo de chamada
```json
{
  "name": "minha-app",
  "subdomain": "app",
  "owner": "seu-usuario",
  "repo": "minha-app",
  "branch": "main",
  "app_type": "docker",
  "port": 3000,
  "env": "NODE_ENV=production\nPORT=3000",
  "setup_webhook": true,
  "deploy": true
}
```

## 3. Verificação Final
Após a execução, informe ao usuário:
- A URL final com HTTPS (`https://<subdomain>.<CLOUDFLARE_BASE_DOMAIN>`)
- O ID da aplicação/compose no Dokploy
- A confirmação de que o webhook de `push` foi criado no repositório GitHub para deploys automáticos na branch configurada.
