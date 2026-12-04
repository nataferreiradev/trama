# trama

> Notas Markdown tecidas por wiki links — com anexos de qualquer formato e busca pelo grafo de referências, direto do terminal.

`trama` guarda suas notas como arquivos `.md` comuns em uma pasta (o *vault*). Os links `[[assim]]` formam um grafo que você pode navegar, visualizar e usar para buscar conteúdo apenas no que está *relacionado* a uma nota.

Sem dependências externas, só a biblioteca padrão do Go.

## Instalação

```sh
go install github.com/nataferreiradev/trama/cmd/trama@latest
```

## Início rápido

```sh
trama init ~/notas
export TRAMA_VAULT=~/notas        # PowerShell: $env:TRAMA_VAULT = "$HOME\notas"

trama new "Projeto Trama" --tags go,cli --body "Usa [[Grafo]] e [[Busca]]."
trama new Grafo --body "BFS sobre os links. Ver [[Busca#Ranking]]."
trama attach especificacao.pdf diagrama.png --to "Projeto Trama" --embed

trama graph "Projeto Trama" --depth 3
trama search ranking --from "Projeto Trama" --depth 2
```

## Sintaxe de links

| Sintaxe | Significado |
|---|---|
| `[[Nota]]` | link para `Nota.md` (em qualquer pasta) |
| `[[pasta/Nota]]` | link pelo caminho, para desambiguar |
| `[[Nota#Seção]]` | link para uma seção |
| `[[Nota\|texto]]` | link com apelido |
| `![[diagrama.png]]` | embed de anexo |
| `[[relatorio.pdf]]` | link para arquivo de qualquer formato |
| `[texto](docs/manual.pdf)` | link Markdown para arquivo local (relativo à nota) |

Links dentro de blocos de código e `código inline` são ignorados. A resolução procura, nesta ordem: caminho relativo à nota, caminho a partir da raiz, nome do arquivo e título (`title:` do frontmatter ou primeiro `# Título`). Em nomes repetidos, vence o arquivo da mesma pasta.

Tags vêm do frontmatter (`tags: [a, b]` ou lista YAML) e de `#tags` no corpo.

## Comandos

| Comando | Descrição |
|---|---|
| `init [dir]` | cria um vault |
| `new <título>` | cria nota (`--tags`, `--dir`, `--body`, `--edit`) |
| `attach <arquivos...>` | copia arquivos para `attachments/` e linka numa nota (`--to`, `--embed`) |
| `ls` | lista arquivos (`--notes`, `--attachments`, `--tag`) |
| `show <nome>` | imprime nota ou anexo de texto |
| `info <nome>` | metadados, tags e contagem de links |
| `open <nome>` | abre no aplicativo padrão do sistema (PDF, imagem...) |
| `edit <nome>` | abre no `$VISUAL` / `$EDITOR` |
| `links <nome>` | links de saída, incluindo quebrados |
| `backlinks <nome>` | quem referencia o arquivo, com a linha de contexto |
| `search <termos...>` | busca textual (veja abaixo) |
| `context <nota>` | concatena o conteúdo da nota e de tudo que ela referencia |
| `graph [nota]` | grafo em `tree`, `dot`, `mermaid` ou `json` |
| `path <a> <b>` | menor caminho entre dois arquivos |
| `orphans` | arquivos sem nenhum link |
| `broken` | links quebrados (sai com código 1 se houver — útil em CI) |
| `tags` | tags e contagem |
| `stats` | resumo do vault |
| `append <nota>` | acrescenta texto ao fim da nota (`--text` ou entrada padrão) |
| `mcp` | inicia o servidor MCP via stdio |

Ajuda de qualquer comando: `trama <comando> --help` ou `trama help <comando>`.

O vault é localizado por `--vault <dir>`, pela variável `TRAMA_VAULT` ou subindo diretórios até encontrar `.trama/`.

### Busca no grafo

```sh
trama search cache                                  # vault inteiro
trama search cache --from "Projeto Trama"           # só a vizinhança (2 saltos, ambos os sentidos)
trama search cache --from Busca --depth 1 --dir out # só o que Busca referencia diretamente
trama search --tag go                               # por tag
```

- todos os termos precisam aparecer (no conteúdo, no caminho ou no título);
- maiúsculas e acentos são ignorados (`acao` encontra `Ação`);
- anexos de texto (`.txt`, `.csv`, `.json`, código...) têm o conteúdo pesquisado; binários (`.pdf`, imagens) só pelo nome;
- com `--from`, o ranking é dividido por `1 + distância`, então o que está mais perto da nota aparece primeiro.

### Contexto referenciado

`trama context <nota> --depth N` imprime a nota e o conteúdo de tudo que ela alcança, em ordem de distância — prático para revisar um tópico inteiro ou alimentar um LLM:

```sh
trama context "Projeto Trama" --depth 2 > contexto.md
```

### Visualização

```sh
trama graph "Projeto Trama" --depth 3                      # árvore no terminal
trama graph --format dot | dot -Tsvg > grafo.svg           # Graphviz
trama graph "Projeto Trama" --format mermaid               # cole num .md do GitHub
trama graph --format json                                  # para outras ferramentas
```

## Servidor MCP

`trama mcp` expõe o vault para Claude e outros clientes [MCP](https://modelcontextprotocol.io) via stdio. Cada chamada relê o vault, então edições feitas por fora aparecem na hora.

| Ferramenta | O que faz |
|---|---|
| `search` | busca textual, com `from`/`depth`/`dir` para restringir ao grafo |
| `read` | conteúdo de uma nota ou anexo de texto |
| `context` | nota + conteúdo de tudo que ela referencia |
| `info`, `links`, `backlinks` | metadados e referências |
| `graph`, `path` | navegação no grafo |
| `list`, `overview` | listagem, estatísticas, tags, quebrados e órfãos |
| `create_note`, `append_note` | escrita (as únicas que alteram o vault) |

**Claude Code:**

```sh
claude mcp add trama -- trama mcp --vault /caminho/do/vault
```

**Claude Desktop** (`claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "trama": {
      "command": "trama",
      "args": ["mcp", "--vault", "C:\\Users\\voce\\notas"]
    }
  }
}
```

## Desenvolvimento

```sh
go test ./...
go build -o trama ./cmd/trama
```

Estrutura:

```
cmd/trama/          ponto de entrada
wikilink/           parser de [[links]] e links Markdown
vault/              varredura, metadados e resolução de nomes
graph/              grafo, BFS, menor caminho, órfãos
search/             busca textual com escopo no grafo
internal/cli/       subcomandos, renderização e ferramentas MCP
internal/mcp/       servidor MCP (JSON-RPC 2.0 sobre stdio)
```

`wikilink`, `vault`, `graph` e `search` são públicos e podem ser importados por
outros módulos (como o [trama_web](../trama_web)).
