package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var version = "dev"

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

type config struct {
	addr     string
	dataDir  string
	interval time.Duration
	roots    multiFlag
	open     bool
	ifClosed bool
	onlyRoot bool
}

func main() {
	cmd := "serve"
	args := os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	cfg := config{}
	fset := flag.NewFlagSet("tokenscope", flag.ExitOnError)
	fset.StringVar(&cfg.addr, "addr", "127.0.0.1:7777", "endereço do painel (só local)")
	fset.StringVar(&cfg.dataDir, "data", DefaultDataDir(), "pasta do banco e do prices.json")
	fset.DurationVar(&cfg.interval, "interval", time.Minute, "intervalo entre leituras dos logs")
	fset.Var(&cfg.roots, "root", "pasta de projetos extra (rotulo=caminho), pode repetir")
	fset.BoolVar(&cfg.onlyRoot, "only-roots", false, "lê só as pastas passadas em -root, sem procurar as do Claude Code")
	fset.BoolVar(&cfg.open, "open", false, "abrir o painel no navegador ao iniciar")
	fset.BoolVar(&cfg.ifClosed, "if-closed", false, "widget: abrir só se a abertura automática estiver ligada e nenhum widget estiver aberto")
	fset.Usage = usage(fset)
	_ = fset.Parse(args)

	var err error
	switch cmd {
	case "serve":
		err = runServe(cfg)
	case "scan":
		err = runScan(cfg)
	case "roots":
		for _, r := range DiscoverRoots(cfg.roots, !cfg.onlyRoot) {
			fmt.Printf("%-16s %s\n", r.Label, r.Path)
		}
	case "mcp":
		err = runMCP(cfg)
	case "install":
		err = Install(cfg)
	case "uninstall":
		err = Uninstall()
	case "open":
		if err = runStart(cfg); err == nil {
			err = openBrowser("http://" + cfg.addr)
		}
	case "start":
		err = runStart(cfg)
	case "chain":
		err = runChain(cfg, strings.Join(fset.Args(), " "))
	case "widget":
		err = runWidget(cfg, fset.Arg(0))
	case "statusline":
		err = runStatusline(cfg, os.Stdin, os.Stdout)
	case "version":
		fmt.Println(version)
	default:
		fset.Usage()
		os.Exit(2)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func usage(fset *flag.FlagSet) func() {
	return func() {
		fmt.Fprintf(os.Stderr, `tokenscope: monitor local do consumo de tokens do Claude Code

Uso: tokenscope [comando] [opções]

Comandos:
  serve      lê os logs continuamente e serve o painel (padrão)
  scan       lê os logs uma vez e sai
  roots      mostra as pastas de logs encontradas
  mcp        servidor MCP (stdio) para o Claude analisar o próprio consumo
  install    instala para iniciar junto com o sistema
  uninstall  remove a inicialização automática
  open       abre o painel no navegador (inicia o serviço se preciso)
  start      inicia o serviço em segundo plano, se ainda não estiver rodando
  widget     abre o widget flutuante numa janela pequena; "widget off" desliga a abertura automática e "widget on" religa
  statusline linha para a barra de status do Claude Code (lê o JSON da entrada)
  chain      guarda a barra de status anterior para aparecer junto com a do tokenscope
  version    mostra a versão

Opções:
`)
		fset.PrintDefaults()
	}
}

func setup(cfg config) (*Scanner, []Root, error) {
	p, err := LoadPricing(filepath.Join(cfg.dataDir, "prices.json"))
	if err != nil {
		return nil, nil, fmt.Errorf("prices.json inválido: %w", err)
	}
	db, err := OpenStore(filepath.Join(cfg.dataDir, "tokenscope.db"))
	if err != nil {
		return nil, nil, err
	}
	pricing = p
	if err := Reprice(db, p); err != nil {
		return nil, nil, err
	}
	roots := DiscoverRoots(cfg.roots, !cfg.onlyRoot)
	for _, r := range roots {
		log.Printf("lendo %s (%s)", r.Path, r.Label)
	}
	return &Scanner{db: db, pricing: p, roots: roots}, roots, nil
}

func runScan(cfg config) error {
	sc, _, err := setup(cfg)
	if err != nil {
		return err
	}
	st, err := sc.ScanAll()
	if err != nil {
		return err
	}
	log.Printf("%d arquivos, %d com novidade, %.1f MB lidos, %d respostas em %s",
		st.Files, st.Changed, float64(st.Bytes)/1e6, st.Messages, st.Duration.Round(time.Millisecond))
	return nil
}

func runServe(cfg config) error {
	sc, roots, err := setup(cfg)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		return fmt.Errorf("não consegui abrir %s (outro tokenscope já está rodando?): %w", cfg.addr, err)
	}
	go func() {
		for {
			st, err := sc.ScanAll()
			if err != nil {
				log.Printf("erro na leitura: %v", err)
			} else if st.Changed > 0 {
				log.Printf("%d arquivos com novidade, %d respostas em %s", st.Changed, st.Messages, st.Duration.Round(time.Millisecond))
			}
			time.Sleep(cfg.interval)
		}
	}()
	url := "http://" + cfg.addr
	log.Printf("painel em %s", url)
	if cfg.open {
		_ = openBrowser(url)
	}
	srv := &Server{addr: cfg.addr, dataDir: cfg.dataDir, db: sc.db, scanner: sc, roots: roots}
	return http.Serve(ln, srv.Handler())
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		if isWSL() {
			cmd = exec.Command("cmd.exe", "/c", "start", url)
		} else {
			cmd = exec.Command("xdg-open", url)
		}
	}
	return cmd.Start()
}
