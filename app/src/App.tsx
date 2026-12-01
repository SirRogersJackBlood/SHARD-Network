import { useCallback, useEffect, useMemo, useState } from "react";
import type { Api, Network, Node, NodeEvent, RewardEpoch, Stake } from "./api/types.ts";
import { DEMO_OPERATOR, mockApi } from "./api/mock.ts";
import { httpApi } from "./api/http.ts";
import { connectWallet, hasWallet, onAccountsChanged } from "./lib/wallet.ts";
import { shortAddress } from "./lib/format.ts";
import { RewardsChart } from "./components/RewardsChart.tsx";
import { ActionsPanel, AttestationPanel, EventsPanel, RelayPanel, StakePanel, StatusPanel } from "./components/Panels.tsx";
import { BlackfrostPage } from "./blackfrost/BlackfrostPage.tsx";

type Config = { api: string | null; chainName: string };
const isDemo = () => new URLSearchParams(location.search).has("demo");

export function App() {
  const [config, setConfig] = useState<Config | null>(null);
  const [demo, setDemo] = useState(isDemo());
  const [address, setAddress] = useState<string | null>(null);
  const [walletError, setWalletError] = useState<string | null>(null);
  // "#/jam" was the feature's working name; old links still land on the right page.
  const routeOf = () => (location.hash === "#/blackfrost" || location.hash === "#/jam" ? "blackfrost" : "operator");
  const [route, setRoute] = useState(routeOf());
  useEffect(() => {
    document.title = route === "blackfrost" ? "Blackfrost Reserve · private transfers · SHARD" : "Operator console · SHARD";
  }, [route]);
  useEffect(() => {
    const on = () => setRoute(routeOf());
    window.addEventListener("hashchange", on);
    on();
    return () => window.removeEventListener("hashchange", on);
  }, []);

  useEffect(() => {
    fetch("config.json", { cache: "no-store" })
      .then((r) => r.json() as Promise<Config>)
      .catch(() => ({ api: null, chainName: "SHARD testnet" }))
      .then((c) => {
        // ?api=http://127.0.0.1:8080 points the console at any verifier, such as a local devnet.
        const override = new URLSearchParams(location.search).get("api");
        setConfig(override ? { ...c, api: override } : c);
      });
    return onAccountsChanged(setAddress);
  }, []);

  const api: Api | null = useMemo(() => (demo ? mockApi : config?.api ? httpApi(config.api) : null), [demo, config]);
  // ?operator=0x... shows any operator's nodes read-only (the data is public); handy on a devnet.
  const viewOnly = new URLSearchParams(location.search).get("operator");
  const viewing = viewOnly && /^0x[0-9a-fA-F]{40}$/.test(viewOnly) ? viewOnly : null;
  const operator = demo ? DEMO_OPERATOR : viewing ?? address;

  const startDemo = () => {
    const u = new URL(location.href);
    u.searchParams.set("demo", "");
    history.replaceState(null, "", u.toString().replace("demo=", "demo"));
    setDemo(true);
  };
  const connect = async () => {
    setWalletError(null);
    try {
      const a = await connectWallet();
      if (!a) setWalletError("No browser wallet found. Install a MetaMask-compatible wallet to connect.");
      setAddress(a);
    } catch (e) {
      setWalletError(e instanceof Error ? e.message : "The wallet refused the connection.");
    }
  };

  return (
    <>
      <header className="bar">
        <a className="brand" href="../index.html"><img src="../assets/logo.svg" alt="" width="40" height="26" />SHARD</a>
        <nav className="tabs" aria-label="Sections">
          <a href="#/" className={route === "operator" ? "on" : ""} aria-current={route === "operator" ? "page" : undefined}>Operator</a>
          <a href="#/blackfrost" className={route === "blackfrost" ? "on" : ""} aria-current={route === "blackfrost" ? "page" : undefined}>Blackfrost</a>
        </nav>
        <nav className="bar-nav">
          <a href="../validators.html">Validators</a>
          <a href="../docs/operator-api.html">API</a>
          {route === "blackfrost" ? (demo ? <span className="wallet-chip demo-chip">Demo data</span> : null) : demo ? <span className="wallet-chip demo-chip">Demo operator</span> : viewing ? (
            <span className="wallet-chip" title={viewing}>Viewing {shortAddress(viewing)}</span>
          ) : address ? (
            <span className="wallet-chip" title={address}>{shortAddress(address)}</span>
          ) : (
            <button className="btn-gold" onClick={connect} title={hasWallet() ? undefined : "No browser wallet detected"}>Connect wallet</button>
          )}
        </nav>
      </header>

      <main className="wrap">
        {demo && <p className="banner banner-demo" role="status">Demo data. {route === "blackfrost" ? "These are not real notes or transfers" : "This is not a real node"}, and SHRD amounts are illustrative only.</p>}
        {walletError && <p className="banner banner-warn" role="alert">{walletError}</p>}

        {!config ? <p className="muted">Loading…</p> : route === "blackfrost" ? (
          <>
            {!demo && !config.api && (
              <p className="banner" role="status">The testnet hasn't started, so there is no live pool yet.{" "}
                <button className="link" onClick={startDemo}>Explore with demo data</button></p>
            )}
            <BlackfrostPage api={config.api} demo={demo} />
          </>
        ) : !api ? (
          <NotStarted onDemo={startDemo} />
        ) : !operator ? (
          <section className="hero-card">
            <h1>Connect the wallet that owns your node's stake</h1>
            <p className="muted">Your wallet address finds your nodes. The console only reads it; nothing is signed.</p>
            <button className="btn-gold" onClick={connect}>Connect wallet</button>
          </section>
        ) : (
          <Console api={api} operator={operator} />
        )}
      </main>

      <footer className="foot-note">
        Design draft. No network or token exists, and nothing here is an offer. Apache-2.0.
      </footer>
    </>
  );
}

function NotStarted({ onDemo }: { onDemo: () => void }) {
  return (
    <section className="hero-card">
      <p className="kicker">Operator console</p>
      <h1>The testnet hasn't started yet</h1>
      <p className="muted">When it does, connect the wallet that owns your node's stake to see its attestation, Relay
        progress, stake, rewards and any penalties, all in one place.</p>
      <div className="row">
        <button className="btn-gold" onClick={onDemo}>Explore with demo data</button>
        <a className="btn-ghost" href="../docs/test-your-hardware.html">Test your hardware</a>
      </div>
    </section>
  );
}

function Console({ api, operator }: { api: Api; operator: string }) {
  const [network, setNetwork] = useState<Network | null>(null);
  const [nodes, setNodes] = useState<Node[] | null>(null);
  const [selected, setSelected] = useState<string | null>(null);
  const [stake, setStake] = useState<Stake | null>(null);
  const [rewards, setRewards] = useState<RewardEpoch[]>([]);
  const [events, setEvents] = useState<NodeEvent[]>([]);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    setError(null);
    Promise.all([api.network(), api.operatorNodes(operator)])
      .then(([n, list]) => { setNetwork(n); setNodes(list); setSelected(list[0]?.id ?? null); })
      .catch((e) => setError(String(e)));
  }, [api, operator]);

  const load = useCallback((id: string) => {
    Promise.all([api.stake(id), api.rewards(id, 48), api.events(id, 10)])
      .then(([s, r, e]) => { setStake(s); setRewards(r); setEvents(e); })
      .catch((e) => setError(String(e)));
  }, [api]);
  useEffect(() => { if (selected) load(selected); }, [selected, load]);

  if (error) return <p className="banner banner-warn" role="alert">Could not load data: {error}</p>;
  if (!nodes || !network) return <p className="muted">Loading…</p>;
  if (nodes.length === 0) return (
    <section className="hero-card">
      <h1>No nodes for this address</h1>
      <p className="muted">{shortAddress(operator)} doesn't own the stake of any enrolled node yet.</p>
    </section>
  );

  const node = nodes.find((n) => n.id === selected) ?? nodes[0];
  return (
    <>
      <div className="node-tabs" role="tablist" aria-label="Your nodes">
        {nodes.map((n) => (
          <button key={n.id} role="tab" aria-selected={n.id === node.id} className={n.id === node.id ? "on" : ""} onClick={() => setSelected(n.id)}>
            <strong>{n.name ?? "Unnamed node"}</strong><span className="mono">{n.id}</span>
          </button>
        ))}
        <span className="epoch">Epoch {network.epoch} · {network.chain_id}</span>
      </div>

      <div className="grid">
        <StatusPanel node={node} network={network} />
        <RelayPanel node={node} network={network} />
        <AttestationPanel node={node} />
        {stake && <StakePanel stake={stake} network={network} />}
        <section className="panel panel-wide"><RewardsChart data={rewards} /></section>
        <EventsPanel events={events} />
        <ActionsPanel />
      </div>
    </>
  );
}
