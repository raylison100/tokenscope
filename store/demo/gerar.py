"""Gera logs fictícios do Claude Code e leituras de limite para as imagens da loja.

Uso: python3 gerar.py <pasta>
Cria <pasta>/projects com os logs. Depois de o tokenscope ler a pasta (serve -only-roots
-root demo=<pasta>/projects -data <pasta>/data), rode com --limites para gravar o histórico
dos limites no banco.
"""
import json
import os
import random
import sqlite3
import sys
import time
import uuid
from datetime import datetime, timedelta, timezone

PROJECTS = {
    "/home/dev/projetos/loja-online": ["Implementar o carrinho com cupom de desconto", "Corrigir o cálculo de frete na finalização", "Refatorar o catálogo para paginação no servidor", "Escrever os testes do checkout"],
    "/home/dev/projetos/api-pagamentos": ["Adicionar o webhook de estorno", "Investigar a lentidão na rota de cobranças", "Migrar a fila de notificações", "Revisar o tratamento de erros do gateway"],
    "/home/dev/projetos/app-mobile": ["Criar a tela de histórico de pedidos", "Ajustar o modo escuro no Android", "Corrigir o login com biometria"],
    "/home/dev/projetos/site-institucional": ["Melhorar o SEO das páginas de produto", "Trocar as imagens por AVIF"],
    "/home/dev/projetos/dados-relatorios": ["Montar o relatório mensal de vendas", "Otimizar a consulta de clientes ativos"],
}
WEIGHT = {"/home/dev/projetos/loja-online": 5, "/home/dev/projetos/api-pagamentos": 4, "/home/dev/projetos/app-mobile": 2,
          "/home/dev/projetos/site-institucional": 1, "/home/dev/projetos/dados-relatorios": 1}
MODELS = [("claude-opus-5-5", 6), ("claude-sonnet-5-5", 3), ("claude-haiku-5-5", 1)]
DURATIONS = [290, 280, 270, 255, 240, 230, 215, 205, 190, 180, 170]
TOOLS = [("Read", 2000, 40000, 6), ("Bash", 300, 20000, 5), ("Grep", 800, 15000, 4), ("Edit", 100, 400, 4),
         ("mcp__github__search_code", 4000, 60000, 1), ("WebFetch", 3000, 30000, 1)]


def pick(pairs):
    total = sum(w for *_, w in pairs)
    r = random.uniform(0, total)
    for item in pairs:
        r -= item[-1]
        if r <= 0:
            return item
    return pairs[-1]


def line(obj):
    return json.dumps(obj, ensure_ascii=False, separators=(",", ":")) + "\n"


def iso(dt):
    return dt.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.") + f"{dt.microsecond // 1000:03d}Z"


def session(out_dir, start, responses, heavy=False):
    cwd = pick([(p, w) for p, w in WEIGHT.items()])[0]
    sid = str(uuid.uuid4())
    model = pick(MODELS)[0] if not heavy else "claude-opus-5-5"
    folder = os.path.join(out_dir, cwd.replace("/", "-"))
    os.makedirs(folder, exist_ok=True)
    base = {"sessionId": sid, "cwd": cwd, "gitBranch": random.choice(["main", "feat/checkout", "fix/frete"]), "entrypoint": "cli", "version": "2.1.0"}
    t = start
    rows = [line({**base, "type": "user", "uuid": str(uuid.uuid4()), "timestamp": iso(t),
                  "message": {"role": "user", "content": random.choice(PROJECTS[cwd])}})]
    ctx = random.randint(18000, 30000)
    for i in range(responses):
        t += timedelta(seconds=random.randint(20, 140))
        grow = random.randint(2500, 9000) if not heavy else random.randint(6000, 14000)
        side = (not heavy) and random.random() < 0.12
        content = []
        results = []
        for _ in range(random.choice([0, 1, 1, 2])):
            name, lo, hi, _ = pick(TOOLS)
            tid = "toolu_" + uuid.uuid4().hex[:20]
            content.append({"type": "tool_use", "id": tid, "name": name, "input": {"arg": "x" * random.randint(20, 200)}})
            results.append({"type": "tool_result", "tool_use_id": tid, "content": "r" * random.randint(lo, hi)})
        usage = {"input_tokens": random.randint(3, 60), "output_tokens": random.randint(150, 2800),
                 "cache_creation_input_tokens": grow, "cache_read_input_tokens": ctx,
                 "cache_creation": {"ephemeral_5m_input_tokens": grow, "ephemeral_1h_input_tokens": 0}}
        rows.append(line({**base, "type": "assistant", "uuid": str(uuid.uuid4()), "timestamp": iso(t), "isSidechain": side,
                          "attributionAgent": "Explore" if side else "", "requestId": "req_" + uuid.uuid4().hex[:16],
                          "message": {"id": "msg_" + uuid.uuid4().hex[:20], "model": model, "role": "assistant", "usage": usage, "content": content}}))
        if results:
            t += timedelta(seconds=random.randint(2, 30))
            rows.append(line({**base, "type": "user", "uuid": str(uuid.uuid4()), "timestamp": iso(t), "message": {"role": "user", "content": results}}))
        ctx += grow
        if ctx > (900000 if heavy else 520000):
            ctx = random.randint(50000, 80000)
    with open(os.path.join(folder, sid + ".jsonl"), "w", encoding="utf-8") as f:
        f.writelines(rows)
    return t


def windows(now_ts):
    """Lists the past 5-hour windows as (reset, minutes until 100%)."""
    reset = now_ts + 100 * 60
    return [(reset - (len(DURATIONS) - i) * 7 * 3600, took) for i, took in enumerate(DURATIONS)]


def logs(root):
    random.seed(7)
    out = os.path.join(root, "projects")
    now = datetime.now().astimezone()
    for back in range(34, -1, -1):
        day = (now - timedelta(days=back)).replace(hour=0, minute=0, second=0, microsecond=0)
        if day.weekday() >= 5 and random.random() < 0.7:
            continue
        n = random.randint(2, 5) + (34 - back) // 9
        for _ in range(n):
            start = day + timedelta(hours=random.choice([9, 10, 10, 11, 14, 15, 15, 16, 17, 20]), minutes=random.randint(0, 59))
            if start > now - timedelta(hours=4):
                continue
            session(out, start, random.randint(15, 90))
    for reset, took in windows(int(now.timestamp())):
        start = datetime.fromtimestamp(reset - 5 * 3600).astimezone()
        if start + timedelta(minutes=took) < now - timedelta(hours=4):
            session(out, start + timedelta(minutes=5), took // 3, heavy=took < 220)
            session(out, start + timedelta(minutes=took // 2), took // 4)
    session(out, now - timedelta(hours=3, minutes=10), 150, heavy=True)
    session(out, now - timedelta(hours=2, minutes=20), 40)
    session(out, now - timedelta(hours=1, minutes=30), 35)


def limits(root):
    db = sqlite3.connect(os.path.join(root, "data", "tokenscope.db"))
    now = int(time.time())
    rows = []
    week_reset = now + int(2.6 * 86400)
    reset = now + 100 * 60
    for r, took in windows(now):
        start = r - 5 * 3600
        for m in range(0, took + 1, 30):
            rows.append((start + m * 60, min(100.0, round(100.0 * m / took, 1)), r, None, None))
    start = reset - 5 * 3600
    for m, p in [(10, 6), (40, 18), (70, 27), (100, 39), (130, 52), (160, 63), (190, 71)]:
        if start + m * 60 <= now:
            rows.append((start + m * 60, float(p), reset, None, None))
    week_start = week_reset - 7 * 86400
    week = []
    for h in range(0, (now - week_start) // 3600 + 1, 3):
        ts = week_start + h * 3600
        week.append((ts, round(min(64.0, h * 64.0 / max(1, (now - week_start) / 3600)), 1)))
    merged = {}
    for ts, fp, fr, _, _ in rows:
        merged[ts] = [fp, fr, None, None]
    for ts, wp in week:
        merged.setdefault(ts, [None, None, None, None])
        merged[ts][2], merged[ts][3] = wp, week_reset
    last = max(merged)
    merged[last][2], merged[last][3] = 64.0, week_reset
    db.execute("DELETE FROM limits")
    db.executemany("INSERT INTO limits (ts, five_pct, five_reset, week_pct, week_reset) VALUES (?, ?, ?, ?, ?)",
                   [(ts, *v) for ts, v in sorted(merged.items())])
    db.commit()


if __name__ == "__main__":
    target = sys.argv[1]
    if "--limites" in sys.argv:
        limits(target)
    else:
        logs(target)
