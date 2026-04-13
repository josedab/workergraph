import type {SidebarsConfig} from '@docusaurus/plugin-content-docs';

const sidebars: SidebarsConfig = {
  docsSidebar: [
    'introduction',
    {
      type: 'category',
      label: 'Getting Started',
      collapsed: false,
      items: [
        'getting-started',
        'quickstart-docker',
        'quickstart-source',
      ],
    },
    {
      type: 'category',
      label: 'Core Concepts',
      items: [
        'core-concepts/operational-graph',
        'core-concepts/adapters',
        'core-concepts/normalization',
        'core-concepts/detection-engine',
        'core-concepts/policies-remediation',
      ],
    },
    {
      type: 'category',
      label: 'Guides',
      items: [
        'guides/connecting-adapters',
        'guides/using-the-dashboard',
        'guides/ai-agent-integration',
        'guides/writing-custom-adapters',
        'guides/writing-custom-detectors',
      ],
    },
    {
      type: 'category',
      label: 'API Reference',
      items: [
        'api-reference/rest-api',
        'api-reference/graphql-api',
        'api-reference/mcp-tools',
        'api-reference/cli',
      ],
    },
    {
      type: 'category',
      label: 'Configuration',
      items: [
        'configuration/server-config',
        'configuration/adapter-config',
      ],
    },
    {
      type: 'category',
      label: 'Deployment',
      items: [
        'deployment/docker-compose',
        'deployment/kubernetes',
      ],
    },
    'architecture',
    'comparison',
    'troubleshooting',
    'contributing',
  ],
};

export default sidebars;
