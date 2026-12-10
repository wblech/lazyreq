# lazyreq — especificação de design

> "Postman para IA": CLI + servidor MCP que armazena collections, requests,
> environments e variáveis, para que uma IA (Claude, Cursor, Codex…) descubra e
> execute requisições HTTP sem precisar de contexto prévio e sem nunca ver segredos.

- **Pacote/projeto:** `lazyreq`
- **Binário:** `lazyreq`, com alias `lazy`
- **Linguagem:** Go, binário único
- **Plataformas:** Linux e macOS
- **Distribuição:** goreleaser → GitHub Releases, Homebrew, AUR, `go install`

---

## 1. Problema

Ao ouvir "testa a criação de audiência", a IA não sabe qual endpoint chamar,
qual body enviar, como autenticar nem quais variáveis são necessárias. O lazyreq
resolve isso com:

1. **Contexto e descoberta (núcleo):** collections pesquisáveis que funcionam
   como documentação executável.
2. **Segredos isolados:** a IA usa tokens e chaves sem nunca ver os valores.
3. **Memória acumulativa:** a IA salva o que descobre e reutiliza depois.
4. **Segurança:** environments protegidos, URLs restritas ao `base_url`, trust
   de comandos.

## 2. Armazenamento

Arquivos YAML são a fonte da verdade. SQLite é só cache derivado (índice de
busca e histórico).

### Escopos
- **Global (padrão, estilo Postman):** `~/.config/lazyreq/`. Funciona sem init
  e é visível de qualquer diretório.
- **Local (opcional, estilo Bruno):** `.lazyreq/` no repo, criado com
  `lazy init`. É encontrado subindo a partir do cwd, como o `.git`.
- CLI e MCP sempre enxergam **global + local**. Em conflito de nome, o
  **local vence**. O `list` mostra a origem (`[global]` / `[local]`).
- A IA salva na collection existente onde ela estiver. Uma collection nova vai
  para o global.
- `lazy mv <collection> --to local|global`.

### Layout
```
<root>/
  collections/
    audiencias/
      collection.yaml        # base_url default, auth, descrição, vars
      environments/
        local.yaml
        staging.yaml
        prod.yaml            # protected: confirm | readonly
      requests/
        create-audience.yaml
        list-audiences.yaml
  env/                       # environment global opcional (vars compartilhadas)
```

Estado local fora do git: `~/.local/state/lazyreq/` (SQLite: índice FTS,
histórico, cookie jars, env ativo, hashes de trust).

## 3. Request (formato)

```yaml
name: Criar audiência
description: Cria audiência numa campanha existente. Requer campaign_id. Retorna 201.
tags: [audiencia, segmento, publico]
seq: 1                          # ordem no runner de pasta
method: POST
path: /campaigns/{{campaign_id}}/audiences
headers: {}
query: {}
body:
  json: { name: "test-{{$uuid}}", type: "static" }
  # ou: text | form | multipart (arquivos relativos à collection)
vars:
  campaign_id:
    description: ID de uma campanha existente
    example: "42"
asserts:
  - status == 201
  - $.id exists
  - $.name startsWith "test-"
  - duration < 2000
capture:
  audience_id: $.id
examples:
  - name: sucesso
    status: 201
    body: { id: "aud_123", name: "test-abc", members: [] }
origin: ai | human | import
verified: true
scripts_unsupported: |         # scripts Postman importados e não convertidos
  ...
```

- `description` é obrigatória quando a IA salva.
- Variáveis dinâmicas: `{{$uuid}}`, `{{$timestamp}}`, `{{$randomEmail}}` etc.
- **Sem JS no MVP.** Asserts e captures declarativos (estilo Hurl). O campo
  `scripts` fica reservado para o futuro.

## 4. Environments, variáveis e segredos

- Environments ficam **dentro de cada collection**.
- **Env ativo:** default global (`lazy env use staging`) com override por
  collection (`--collection audiencias`). A IA pode passar `env` por chamada
  sem alterar o estado.
- **Resolução de variáveis** (da mais forte para a mais fraca): override da
  chamada → runtime (captures) → environment → collection → global.
- **Variável faltando:**
  - CLI: prompt interativo (`--save-env` para persistir).
  - MCP com elicitation: pede ao usuário pelo cliente.
  - MCP sem elicitation: retorna `missing: [var]` com descrição e exemplo.
- **Segredos:** declarados no YAML sem valor (`api_token: { secret: true }`).
  O valor fica no **keychain do SO** (`zalando/go-keyring`: Keychain no macOS,
  Secret Service no Linux), sob a chave `lazyreq/<escopo>/<collection>/<env>/<var>`.
  - Fallback para quando não há Secret Service: arquivo criptografado com
    senha mestra, ou `.env` com permissão 600.
  - Nunca são devolvidos à IA (`•••`). São mascarados em respostas, headers,
    logs e histórico.
- **Proteção** por environment:
  - `protected: false`: livre.
  - `protected: confirm`: métodos de escrita só via `run_protected`, que usa a
    aprovação de ferramenta do cliente e elicitation quando houver.
  - `protected: readonly`: só GET/HEAD.

## 5. Autenticação

Definida na collection, com override por request. O MCP cuida dela sozinho e
a IA nunca vê o token.

Tipos no MVP: `bearer`, `basic`, `apikey`, `oauth2_client_credentials`,
`request` (login via request da collection + extract) e **`command`**.

```yaml
auth:
  type: command
  command: ["minha-cli", "token", "--env", "{{env_name}}"]   # array, sem shell
  extract: stdout            # ou json: $.access_token | regex
  cache_ttl: 50m
  refresh_on: [401, 403]
  apply:
    header: X-Custom-Auth
    value: Bearer {{token}}
```

- Token em cache com TTL. Em 401/403, renova e repete a request **uma vez**.
- Se a renovação falhar, devolve um erro claro ("rode `minha-cli login`").
- **Trust:** cada `auth.command` precisa ser aprovado por hash
  (`lazy trust`, estilo direnv). Se o comando mudar, ele é bloqueado até nova
  aprovação.
- **A IA nunca pode criar nem alterar blocos `auth` do tipo `command`.**
- OAuth2 com browser (authorization code/PKCE) fica para depois.

## 6. Ferramentas MCP

| Tool | Função |
|---|---|
| `list(collection?, detail?)` | Catálogo: uma linha por request + primeira frase da descrição. Acima de ~50 requests, mostra só a árvore com contagens e sugere `search` |
| `search(query)` | FTS5 (top 10, com descrição) |
| `get(request)` | Detalhes completos: descrição, body, vars (e quais faltam), examples |
| `run(request, env?, vars?, body_patch?, select?)` | Executa. Recusa escrita em env `confirm`/`readonly` |
| `run_protected(...)` | Igual ao `run`, para env `confirm`. O cliente sempre pede aprovação |
| `run_raw(collection, method, path, ...)` | Request avulsa, **relativa ao `base_url`**, herdando a auth |
| `run_folder(collection/pasta, env?)` | Runner por `seq`, com captures encadeados |
| `save(request)` | Salva o que a IA aprendeu (regras abaixo) |
| `env_status()` | Env ativo por collection, vars, segredos como `•••` |
| `history(n)` / `response(id, jsonpath?)` | Histórico e consulta de respostas completas |

**Regras do `save`:**
- O request precisa ter rodado com sucesso (2xx) antes. A resposta vira
  `example` automaticamente.
- `description` é obrigatória.
- Entra direto no arquivo (revisão via git) com `origin: ai`.
  `verified: true` quando os asserts passarem numa execução real ou quando o
  humano aprovar.
- Proibido `auth.command`.

As **instructions** do servidor MCP orientam a IA: "antes de usar curl ou
adivinhar endpoints, use `search`/`list`; após descobrir algo que funcionou,
use `save`".

## 7. Busca

- SQLite FTS5 com tokenizers `unicode61 remove_diacritics` + `trigram` (match
  parcial e sem acento, útil para português).
- Pesos: `name`, `tags` > `description` > `method` + `path` > campos de
  body/params > nome da collection/pasta.
- Índice reconstruído automaticamente quando o mtime/hash dos YAML muda.
- **Sem embeddings:** a IA faz a parte semântica (reformula e traduz).

## 8. Resposta devolvida à IA

```
POST /campaigns/42/audiences → 201 Created (312ms) [env: staging]
asserts: ✓ 4/4
captured: audience_id = aud_9f2
headers: content-type: application/json, x-request-id: abc123
body (1.2 KB): { ... }
response_id: r_0193
```

- Body limitado a **8 KB** (configurável). Acima disso: começo + esqueleto
  (chaves/tipos, arrays resumidos).
- `select: jsonpath` na própria chamada.
- Headers filtrados (content-type, location, request-id, rate-limit).
  `verbose` mostra todos.
- Mascaramento de qualquer valor secreto que apareça.
- Histórico: 7 dias / 500 respostas, bodies grandes comprimidos.

## 9. Executor HTTP

- Body: JSON, texto, form-urlencoded, multipart (arquivos **só dentro da pasta
  da collection**).
- Query, path params, headers, HTTP/2.
- Cookie jar por collection + env, persistido.
- Redirects seguidos; **header de auth removido ao sair do host**.
- Timeout padrão de 30s, configurável.
- TLS por env: CA customizada, mTLS (certificado de cliente como segredo),
  `insecure`.
- Proxy: `HTTP(S)_PROXY` + configuração por env.
- Sem retry automático (exceto renovação de auth).
- Fora do MVP: GraphQL dedicado, gRPC, WebSocket, SSE, streaming.

## 10. Import / export

**Import (todos no MVP, nesta ordem de implementação):**
1. OpenAPI 3.x (arquivo ou URL; `summary` → `name`, `description` →
   `description`, body de exemplo gerado do schema)
2. Swagger 2.0 (convertido para OpenAPI 3)
3. Postman Collection v2.1 + Postman Environment (segredos → keychain;
   scripts simples → asserts/captures; o resto → `scripts_unsupported`)
4. cURL (detecta tokens em headers e oferece mover para segredo)
5. Bruno
6. Insomnia
7. `.http` (REST Client / JetBrains)

**Reimport** (`--update`): faz merge preservando descrição, tags, asserts,
captures e examples editados. Atualiza método, path e schema.

**Export:** `lazy export curl <request>` (sem segredos, com placeholders).

## 11. CLI

```
lazy init
lazy import openapi|swagger|postman|postman-env|curl|bruno|insomnia|http <src> [--as nome] [--update]
lazy ls [collection]
lazy search <query>
lazy run <collection/request> [--env X] [-v k=v] [--save-env]
lazy run <collection/pasta>/            # runner por seq
lazy env use <env> [--collection X]
lazy env status
lazy secret set|rm <collection>/<env> <var>
lazy trust [collection]
lazy mv <collection> --to local|global
lazy history | lazy show <response_id>
lazy export curl <request>
lazy mcp                                # servidor stdio
lazy mcp install claude-code|cursor|claude-desktop|codex
```

- Saída para CI: códigos de saída + relatórios JUnit/JSON no runner.
- `mcp install claude-code` sugere a regra de permissão: `run_protected`
  sempre pergunta.

## 12. Arquitetura

```
cmd/lazyreq/            # entrypoint (alias lazy)
internal/core/          # biblioteca: modelos, loader, resolver de vars, executor,
                        # auth, asserts/captures, runner, segredos, índice
internal/cli/           # cobra
internal/mcp/           # modelcontextprotocol/go-sdk
internal/importers/     # openapi, swagger, postman, curl, bruno, insomnia, http
```

O núcleo é independente da interface e será reutilizado pela TUI.

## 13. Fora do MVP / roadmap

- **v0.2:** TUI estilo lazygit (Bubble Tea).
- Scripts JS em sandbox (goja/QuickJS, subconjunto do `pm`).
- OAuth2 com browser (PKCE).
- GraphQL, gRPC, WebSocket, SSE.
- Captura automática de requests como itens da collection.
