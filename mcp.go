package main

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

const mcpInstructions = `tokenscope lê os logs locais do Claude Code e mostra onde os tokens estão sendo gastos.

Como investigar:
1. where_to_act: os padrões que mais pesam no período, com o que fazer.
2. top_spenders: ranking por project, session, model, tool, command (comando do Bash e do PowerShell), mcp_server, skill, agent, origin, effort, day, hour ou branch.
3. tool_detail: abre uma ferramenta, servidor MCP, skill ou comando do terminal do ranking (comandos que rodou, sessões e projetos que mais usaram, maiores chamadas).
4. session_detail: abre uma sessão (respostas mais caras, saltos de contexto com a ferramenta que causou, compactações).
5. usage_summary: totais de tokens e custo por tipo, e quantas vezes o contexto foi compactado.

Leitura dos números:
- Custo em dólar pelo preço de tabela da API; em assinatura é o equivalente, não a cobrança.
- Leitura de cache = reler o contexto a cada resposta. Contexto grande e sessão longa multiplicam esse custo.
- Escrita de cache = contexto novo ou reescrito (cache expirado, mudança no início da conversa).
- Tokens de ferramenta são estimados pelo tamanho do resultado (caracteres / 4).
- Compactação automática = a conversa encheu a janela de contexto; é sinal de sessão longa demais.
Em assinatura de valor fixo, o que pesa no limite é o volume de tokens: priorize por tokens; use o dólar quando o usuário pedir custo.`

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

var periodProps = map[string]any{
	"days":    map[string]any{"type": "integer", "description": "Últimos N dias, hoje incluso. 0 = todo o histórico. Padrão 30."},
	"project": map[string]any{"type": "string", "description": "Caminho exato do projeto (como aparece em top_spenders). Opcional."},
	"source":  map[string]any{"type": "string", "description": "Origem dos logs, por exemplo windows ou wsl:Ubuntu. Opcional."},
}

func withProps(extra map[string]any, required ...string) map[string]any {
	props := map[string]any{}
	for k, v := range periodProps {
		props[k] = v
	}
	for k, v := range extra {
		props[k] = v
	}
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

var mcpTools = []mcpTool{
	{
		Name:        "where_to_act",
		Description: "Lista os padrões que mais concentram gasto no período (sessões longas, releitura de contexto, cache reescrito, ferramentas com resultado grande, subagentes, modelo caro), cada um com valor, participação e ação recomendada. Comece por aqui.",
		InputSchema: withProps(nil),
	},
	{
		Name:        "top_spenders",
		Description: "Ranking do período por uma dimensão. Para project, session, model, agent, origin, effort, day, hour, weekday, branch e source ordena por tokens (ou custo com order=cost); para tool, command, mcp_server e skill ordena pelos tokens estimados devolvidos ao contexto; command detalha o Bash e o PowerShell pelo programa rodado (git log, grep, docker compose).",
		InputSchema: withProps(map[string]any{
			"dimension": map[string]any{"type": "string", "enum": []string{"project", "session", "model", "tool", "command", "mcp_server", "skill", "agent", "origin", "effort", "day", "hour", "weekday", "branch", "source"}},
			"limit":     map[string]any{"type": "integer", "description": "Máximo de linhas, padrão 15."},
			"order":     map[string]any{"type": "string", "enum": []string{"tokens", "cost"}, "description": "Ordenar por tokens (padrão) ou por custo."},
		}, "dimension"),
	},
	{
		Name:        "tool_detail",
		Description: "Detalha um item do ranking de ferramentas no período: chamadas, caracteres devolvidos ao contexto (tokens estimados = result_chars / 4), média e maior chamada, erros; os comandos que rodou (Bash e PowerShell), as ferramentas de um servidor MCP, as sessões (com session_id e título) e os projetos que mais usaram e as maiores chamadas. Use depois de top_spenders com dimension tool, command, mcp_server ou skill para entender onde e por que o item pesa; abra as sessões citadas com session_detail.",
		InputSchema: withProps(map[string]any{
			"kind": map[string]any{"type": "string", "enum": []string{"tool", "command", "mcp_server", "skill"}, "description": "Tipo do item: tool (ex.: Bash, Read), command (ex.: cat, git log), mcp_server ou skill."},
			"name": map[string]any{"type": "string", "description": "Nome exato como aparece em top_spenders."},
		}, "kind", "name"),
	},
	{
		Name:        "session_detail",
		Description: "Detalha uma sessão: resumo, respostas mais caras com as ferramentas chamadas, ferramentas que mais encheram o contexto, curva de crescimento do contexto, os maiores saltos de contexto com as ferramentas que os causaram e cada compactação (automática ou manual, tokens antes e depois).",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"session_id": map[string]any{"type": "string", "description": "Id da sessão ou os primeiros 8 caracteres."},
			},
			"required":             []string{"session_id"},
			"additionalProperties": false,
		},
	},
	{
		Name:        "limit_status",
		Description: "Uso dos limites do plano (janela de 5 horas e semanal): percentual, quando reinicia, previsão de estouro, o que consumiu a janela atual (sessões, modelos, projetos, ferramentas), recomendações e o histórico de quanto cada janela durou. Use quando o usuário falar de limite estourando ou acabando rápido. Depende da barra de status do tokenscope estar ligada.",
		InputSchema: withProps(nil),
	},
	{
		Name:        "usage_summary",
		Description: "Totais do período: tokens e custo, tokens por tipo (entrada, saída, escrita e leitura de cache) e custo de cada tipo, respostas, sessões, contexto médio, compactações e o consumo por dia.",
		InputSchema: withProps(nil),
	},
}

type mcpServer struct {
	scanner  *Scanner
	out      io.Writer
	mu       sync.Mutex
	lastScan time.Time
}

// RunMCP serves the MCP protocol over stdin and stdout until stdin closes.
func RunMCP(sc *Scanner, in io.Reader, out io.Writer) error {
	s := &mcpServer{scanner: sc, out: out}
	r := bufio.NewReaderSize(in, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 1 {
			s.handle(line)
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (s *mcpServer) handle(line []byte) {
	var req rpcRequest
	if err := json.Unmarshal(line, &req); err != nil {
		s.reply(nil, nil, &rpcError{Code: -32700, Message: "JSON inválido"})
		return
	}
	if len(req.ID) == 0 {
		return
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-06-18"
		}
		s.reply(req.ID, map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "tokenscope", "version": version},
			"instructions":    mcpInstructions,
		}, nil)
	case "ping":
		s.reply(req.ID, map[string]any{}, nil)
	case "tools/list":
		s.reply(req.ID, map[string]any{"tools": mcpTools}, nil)
	case "tools/call":
		s.reply(req.ID, s.call(req.Params), nil)
	default:
		s.reply(req.ID, nil, &rpcError{Code: -32601, Message: "método não suportado: " + req.Method})
	}
}

func (s *mcpServer) reply(id json.RawMessage, result any, rerr *rpcError) {
	msg := map[string]any{"jsonrpc": "2.0", "id": id}
	if rerr != nil {
		msg["error"] = rerr
	} else {
		msg["result"] = result
	}
	b, _ := json.Marshal(msg)
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.out.Write(append(b, '\n'))
}

type toolArgs struct {
	Days      *int   `json:"days"`
	Project   string `json:"project"`
	Source    string `json:"source"`
	Dimension string `json:"dimension"`
	Limit     int    `json:"limit"`
	SessionID string `json:"session_id"`
	Order     string `json:"order"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
}

func (s *mcpServer) call(raw json.RawMessage) map[string]any {
	var p struct {
		Name      string   `json:"name"`
		Arguments toolArgs `json:"arguments"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return toolError(fmt.Errorf("argumentos inválidos: %w", err))
	}
	s.refresh()
	a := p.Arguments
	days := 30
	if a.Days != nil {
		days = *a.Days
	}
	q := QueryForDays(days)
	q.Project, q.Source, q.Order = a.Project, a.Source, a.Order
	if q.Order == "" {
		q.Order = "tokens"
	}
	db := s.scanner.db

	var result any
	var err error
	switch p.Name {
	case "where_to_act":
		var ins []Insight
		ins, err = Insights(db, q)
		result = map[string]any{"period_days": days, "insights": ins}
	case "top_spenders":
		result, err = Ranking(db, q, a.Dimension, a.Limit)
	case "tool_detail":
		kind, ok := map[string]string{"tool": "tool", "command": "command", "mcp_server": "server", "skill": "skill"}[a.Kind]
		if !ok || a.Name == "" {
			err = fmt.Errorf("informe kind (tool, command, mcp_server ou skill) e name")
			break
		}
		var d map[string]any
		d, err = ToolDetail(db, q, kind, a.Name)
		if err == nil && emptyDetail(d) {
			err = notFoundError(db, q, a.Kind, a.Name)
		}
		if err == nil {
			d["kind"], d["period_days"] = a.Kind, days
			result = d
		}
	case "session_detail":
		result, err = SessionDetail(db, a.SessionID)
	case "limit_status":
		result, err = LimitReport(db, time.Now().Unix())
	case "usage_summary":
		var o map[string]any
		o, err = Overview(db, q)
		if err == nil {
			result = map[string]any{"period_days": days, "totals": o["totals"], "compactions": o["compactions"], "daily": o["daily"]}
		}
	default:
		err = fmt.Errorf("ferramenta desconhecida: %s", p.Name)
	}
	if err != nil {
		return toolError(err)
	}
	b, _ := json.MarshalIndent(result, "", " ")
	return map[string]any{"content": []map[string]any{{"type": "text", "text": string(b)}}}
}

// emptyDetail reports whether a tool detail found no calls.
func emptyDetail(d map[string]any) bool {
	rows, _ := d["summary"].([]map[string]any)
	if len(rows) == 0 {
		return true
	}
	n, _ := rows[0]["calls"].(int64)
	return n == 0
}

// notFoundError explains that nothing matched and lists the closest names of that kind in the period.
func notFoundError(db *sql.DB, q Query, kind, name string) error {
	dim := map[string]string{"tool": "tool", "command": "command", "mcp_server": "mcp_server", "skill": "skill"}[kind]
	if dim == "" {
		return fmt.Errorf("kind deve ser tool, command, mcp_server ou skill")
	}
	rows, err := Ranking(db, q, dim, 200)
	if err != nil {
		return fmt.Errorf("nada encontrado para %s %q no período", kind, name)
	}
	var names, close []string
	needle := strings.ToLower(name)
	for _, r := range rows {
		if v, ok := r["name"].(string); ok && v != "" {
			names = append(names, v)
			if strings.Contains(strings.ToLower(v), needle) {
				close = append(close, v)
			}
		}
	}
	if len(close) == 0 {
		close = names
	}
	if len(close) > 15 {
		close = close[:15]
	}
	return fmt.Errorf("nada encontrado para %s %q no período. Use o nome exato de top_spenders: %s", kind, name, strings.Join(close, ", "))
}

func (s *mcpServer) refresh() {
	if time.Since(s.lastScan) < 30*time.Second {
		return
	}
	if _, err := s.scanner.ScanAll(); err != nil {
		log.Printf("erro na leitura: %v", err)
	}
	s.lastScan = time.Now()
}

func toolError(err error) map[string]any {
	return map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": err.Error()}}}
}

func runMCP(cfg config) error {
	log.SetOutput(os.Stderr)
	sc, _, err := setup(cfg)
	if err != nil {
		return err
	}
	return RunMCP(sc, os.Stdin, os.Stdout)
}
