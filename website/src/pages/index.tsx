import type {ReactNode} from 'react';
import Link from '@docusaurus/Link';
import Layout from '@theme/Layout';
import useDocusaurusContext from '@docusaurus/useDocusaurusContext';

const features = [
  {
    title: '🔌 Multi-System Adapters',
    description: 'Sidekiq, Celery, BullMQ, and generic webhook support land in one normalized control plane.',
  },
  {
    title: '📊 Operational Graph',
    description: 'Query relationships between queues, jobs, workers, attempts, pools, incidents, and policies.',
  },
  {
    title: '🚨 Smart Detection',
    description: 'Detect retry storms, stalled queues, backlog growth, heartbeat gaps, and dead-letter surges automatically.',
  },
  {
    title: '🤖 AI-Ready MCP',
    description: 'Expose a read-only Model Context Protocol surface so AI agents can inspect worker operations safely.',
  },
  {
    title: '🔍 REST & GraphQL',
    description: 'Investigate operational state through HTTP JSON endpoints or targeted GraphQL queries.',
  },
  {
    title: '🖥️ Live Dashboard',
    description: 'Use the Next.js dashboard for a dark-theme SRE view of queue health, incidents, workers, and policies.',
  },
];

const architecture = String.raw`+--------------------------------------------------------------------------------+
|                               WorkerGraph Control Plane                        |
+--------------------------------------------------------------------------------+
| UI Dashboard | REST API | GraphQL API | MCP Server | Webhooks | SSE/Streaming |
+-------------------------+----------------------------+---------------------------+
                          |                            |
                          v                            v
                  +---------------+           +-------------------+
                  | Query Service |<--------->| Policy / Auth     |
                  +-------+-------+           +---------+---------+
                          |                             |
                          v                             v
               +----------------------+      +----------------------+
               | Operational Graph DB |      | Audit / Evidence Log |
               +----------+-----------+      +----------+-----------+
                          ^                             ^
                          |                             |
               +----------+-----------+      +----------+-----------+
               | Normalization Engine |<-----| Detection Engine      |
               +----------+-----------+      +----------------------+
                          ^
                          |
              +-----------+---------------------------------------------------+
              |                   Event Bus / Ingest Pipeline                  |
              +-----------+------------+-------------+-------------+-----------+
                          ^            ^             ^             ^
                          |            |             |             |
                +---------+--+ +-------+---+ +-------+---+ +------+-------+
                | Sidekiq    | | Celery    | | BullMQ    | | Temporal /   |
                | Adapter    | | Adapter   | | Adapter   | | Generic SDK  |
                +------------+ +-----------+ +-----------+ +--------------+`;

export default function Home(): ReactNode {
  const {siteConfig} = useDocusaurusContext();

  return (
    <Layout title="Operational graph for worker pools" description={siteConfig.tagline}>
      <header className="hero hero--primary">
        <div className="container padding-vert--xl">
          <div className="badge-row">
            <span className="badge badge--secondary">Go backend</span>
            <span className="badge badge--secondary">Next.js dashboard</span>
            <span className="badge badge--secondary">MCP for AI agents</span>
          </div>
          <h1 className="hero__title">Turn your worker pools into a queryable, AI-readable operational graph</h1>
          <p className="hero__subtitle">
            WorkerGraph normalizes noisy queue and worker events into one operational model for humans,
            automation, and AI agents.
          </p>
          <div className="install-block">docker compose up -d</div>
          <div className="margin-top--lg">
            <Link className="button button--primary button--lg margin-right--md" to="/docs/getting-started">
              Get Started in 5 Minutes
            </Link>
            <Link className="button button--secondary button--lg" to="/docs/api-reference/rest-api">
              Explore the API
            </Link>
          </div>
        </div>
      </header>

      <main className="container margin-vert--xl">
        <section className="margin-bottom--xl">
          <div className="feature-grid">
            {features.map((feature) => (
              <article key={feature.title} className="feature-card">
                <h3>{feature.title}</h3>
                <p>{feature.description}</p>
              </article>
            ))}
          </div>
        </section>

        <section className="margin-bottom--xl">
          <div className="row">
            <div className="col col--6">
              <h2>Built for distributed worker operations</h2>
              <p>
                WorkerGraph sits above Sidekiq, Celery, BullMQ, and generic emitters. It converts queue snapshots,
                job events, worker heartbeats, and retry behavior into a shared graph you can inspect through REST,
                GraphQL, MCP, or the dashboard.
              </p>
              <p>
                Use it to answer questions like: which queue owns this incident, which workers are saturated, which
                jobs are dead-lettering, and which remediation steps require approval.
              </p>
            </div>
            <div className="col col--6">
              <h2>Fast path to value</h2>
              <ul>
                <li>Start locally with Docker Compose.</li>
                <li>Verify health at <code>http://localhost:8080/health</code>.</li>
                <li>Open the dashboard at <code>http://localhost:3000</code>.</li>
                <li>Query queues, jobs, workers, incidents, and policies immediately.</li>
              </ul>
            </div>
          </div>
        </section>

        <section className="margin-bottom--xl">
          <h2>Architecture</h2>
          <p>
            The control plane combines ingest adapters, normalization, a graph-oriented store, a detection engine,
            and multiple read surfaces.
          </p>
          <pre style={{overflowX: 'auto'}}>
            <code>{architecture}</code>
          </pre>
        </section>

        <section className="text--center margin-bottom--xl">
          <h2>Get Started in 5 Minutes</h2>
          <p>Bring up the demo stack, verify the APIs, and start exploring queue health right away.</p>
          <Link className="button button--primary button--lg" to="/docs/getting-started">
            Open the Getting Started Guide
          </Link>
        </section>
      </main>
    </Layout>
  );
}
