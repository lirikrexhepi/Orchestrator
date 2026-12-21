import type { InstalledMCPServer } from './McpServersWindow';

export type AppCategory =
  | 'all'
  | 'productivity'
  | 'communication'
  | 'design'
  | 'code'
  | 'data';

export interface AppFieldSpec {
  key: string;
  label: string;
  kind: 'env' | 'header' | 'arg';
  placeholder: string;
  secret?: boolean;
  required?: boolean;
  valuePrefix?: string;
}

export interface CatalogApp {
  id: string;
  serverKey: string;
  name: string;
  category: Exclude<AppCategory, 'all'>;
  description: string;
  monogram: string;
  transport: 'http' | 'sse' | 'stdio';
  url?: string;
  command?: string;
  args?: string[];
  fields?: AppFieldSpec[];
  matchTokens: string[];
}

export const APP_CATEGORIES: ReadonlyArray<{ id: AppCategory; label: string }> = [
  { id: 'all', label: 'All' },
  { id: 'productivity', label: 'Productivity' },
  { id: 'communication', label: 'Communication' },
  { id: 'design', label: 'Design' },
  { id: 'code', label: 'Code' },
  { id: 'data', label: 'Data' },
];

export const APP_CATALOG: ReadonlyArray<CatalogApp> = [
  // Productivity
  {
    id: 'notion',
    serverKey: 'notion',
    name: 'Notion',
    category: 'productivity',
    description: 'Search, read, and write pages and databases',
    monogram: 'N',
    transport: 'http',
    url: 'https://mcp.notion.com/mcp',
    matchTokens: ['notion', 'mcp.notion.com'],
  },
  {
    id: 'google-calendar',
    serverKey: 'google-calendar',
    name: 'Google Calendar',
    category: 'productivity',
    description: 'View your schedule and manage events',
    monogram: 'GC',
    transport: 'stdio',
    command: 'npx',
    args: ['-y', '@cocal/google-calendar-mcp'],
    matchTokens: ['google-calendar', 'calendar-mcp'],
  },
  {
    id: 'google-drive',
    serverKey: 'google-drive',
    name: 'Google Drive',
    category: 'productivity',
    description: 'Search and open files stored in Drive',
    monogram: 'GD',
    transport: 'stdio',
    command: 'npx',
    args: ['-y', '@modelcontextprotocol/server-gdrive'],
    matchTokens: ['google-drive', 'server-gdrive', 'gdrive'],
  },
  {
    id: 'google-docs',
    serverKey: 'google-docs',
    name: 'Google Docs',
    category: 'productivity',
    description: 'Read and update documents directly',
    monogram: 'DO',
    transport: 'stdio',
    command: 'npx',
    args: ['-y', 'google-docs-mcp'],
    matchTokens: ['google-docs', 'google-docs-mcp'],
  },
  {
    id: 'dropbox',
    serverKey: 'dropbox',
    name: 'Dropbox',
    category: 'productivity',
    description: 'Browse files and folders in Dropbox',
    monogram: 'DB',
    transport: 'stdio',
    command: 'npx',
    args: ['-y', 'dropbox-mcp-server'],
    matchTokens: ['dropbox', 'dropbox-mcp'],
  },
  {
    id: 'falacy',
    serverKey: 'falacy',
    name: 'Falacy',
    category: 'productivity',
    description: 'Read boards, tickets, and visual notes',
    monogram: 'F',
    transport: 'http',
    url: 'https://falacy.xyz/api/mcp',
    fields: [
      {
        key: 'Authorization',
        label: 'API key',
        kind: 'header',
        placeholder: 'FALACY_API_KEY',
        secret: true,
        required: true,
        valuePrefix: 'Bearer ',
      },
    ],
    matchTokens: ['falacy', 'falacy.xyz'],
  },
  // Communication
  {
    id: 'gmail',
    serverKey: 'gmail',
    name: 'Gmail',
    category: 'communication',
    description: 'Read, search, and draft emails',
    monogram: 'M',
    transport: 'stdio',
    command: 'npx',
    args: ['-y', '@gongrzhe/server-gmail-autoauth-mcp'],
    matchTokens: ['gmail', 'server-gmail'],
  },
  {
    id: 'slack',
    serverKey: 'slack',
    name: 'Slack',
    category: 'communication',
    description: 'Post updates and read channels',
    monogram: 'SL',
    transport: 'stdio',
    command: 'npx',
    args: ['-y', '@modelcontextprotocol/server-slack'],
    fields: [
      {
        key: 'SLACK_BOT_TOKEN',
        label: 'Bot token',
        kind: 'env',
        placeholder: 'xoxb-...',
        secret: true,
        required: true,
      },
      {
        key: 'SLACK_TEAM_ID',
        label: 'Team ID',
        kind: 'env',
        placeholder: 'T0123456789',
        required: true,
      },
    ],
    matchTokens: ['slack', 'server-slack'],
  },
  {
    id: 'zoom',
    serverKey: 'zoom',
    name: 'Zoom',
    category: 'communication',
    description: 'Manage meetings and transcripts',
    monogram: 'ZM',
    transport: 'stdio',
    command: 'npx',
    args: ['-y', '@zoom/mcp-server'],
    matchTokens: ['zoom', '@zoom/mcp'],
  },
  {
    id: 'discord',
    serverKey: 'discord',
    name: 'Discord',
    category: 'communication',
    description: 'Read messages and reply in channels',
    monogram: 'DC',
    transport: 'stdio',
    command: 'npx',
    args: ['-y', 'mcp-discord'],
    fields: [
      {
        key: 'DISCORD_TOKEN',
        label: 'Bot token',
        kind: 'env',
        placeholder: 'Discord bot token',
        secret: true,
        required: true,
      },
    ],
    matchTokens: ['discord', 'mcp-discord'],
  },
  // Code
  {
    id: 'github',
    serverKey: 'github',
    name: 'GitHub',
    category: 'code',
    description: 'Issues, pull requests, and repository access',
    monogram: 'GH',
    transport: 'stdio',
    command: 'npx',
    args: ['-y', '@modelcontextprotocol/server-github'],
    fields: [
      {
        key: 'GITHUB_PERSONAL_ACCESS_TOKEN',
        label: 'Personal access token',
        kind: 'env',
        placeholder: 'ghp_...',
        secret: true,
        required: true,
      },
    ],
    matchTokens: ['github', 'server-github'],
  },
  {
    id: 'linear',
    serverKey: 'linear',
    name: 'Linear',
    category: 'code',
    description: 'Issues, projects, and active cycles',
    monogram: 'LN',
    transport: 'http',
    url: 'https://mcp.linear.app/mcp',
    matchTokens: ['linear', 'mcp.linear.app'],
  },
  {
    id: 'jira',
    serverKey: 'jira',
    name: 'Jira',
    category: 'code',
    description: 'Track issues, sprints, and Confluence',
    monogram: 'JR',
    transport: 'sse',
    url: 'https://mcp.atlassian.com/v1/sse',
    matchTokens: ['jira', 'atlassian'],
  },
  {
    id: 'sentry',
    serverKey: 'sentry',
    name: 'Sentry',
    category: 'code',
    description: 'Inspect production errors and traces',
    monogram: 'SN',
    transport: 'http',
    url: 'https://mcp.sentry.dev/mcp',
    matchTokens: ['sentry', 'mcp.sentry.dev'],
  },
  {
    id: 'context7',
    serverKey: 'context7',
    name: 'Context7',
    category: 'code',
    description: 'Up-to-date docs for libraries and SDKs',
    monogram: 'C7',
    transport: 'http',
    url: 'https://mcp.context7.com/mcp',
    matchTokens: ['context7', 'mcp.context7.com'],
  },
  // Design
  {
    id: 'figma',
    serverKey: 'figma',
    name: 'Figma',
    category: 'design',
    description: 'Inspect files, frames, and design tokens',
    monogram: 'FG',
    transport: 'http',
    url: 'https://mcp.figma.com/mcp',
    matchTokens: ['figma', 'mcp.figma.com'],
  },
  {
    id: 'paper',
    serverKey: 'paper',
    name: 'Paper',
    category: 'design',
    description: 'Read and edit local Paper canvases',
    monogram: 'PA',
    transport: 'http',
    url: 'http://127.0.0.1:29979/mcp',
    matchTokens: ['paper', '127.0.0.1:29979'],
  },
  // Data
  {
    id: 'postgres',
    serverKey: 'postgres',
    name: 'Postgres',
    category: 'data',
    description: 'Inspect schemas and run read queries',
    monogram: 'PG',
    transport: 'stdio',
    command: 'npx',
    args: ['-y', '@modelcontextprotocol/server-postgres'],
    fields: [
      {
        key: 'POSTGRES_URL',
        label: 'Connection URL',
        kind: 'arg',
        placeholder: 'postgresql://user:pass@host/db',
        secret: true,
        required: true,
      },
    ],
    matchTokens: ['postgres', 'server-postgres'],
  },
  {
    id: 'supabase',
    serverKey: 'supabase',
    name: 'Supabase',
    category: 'data',
    description: 'Manage tables, auth, and edge functions',
    monogram: 'SB',
    transport: 'http',
    url: 'https://mcp.supabase.com/mcp',
    matchTokens: ['supabase', 'mcp.supabase.com'],
  },
  {
    id: 'stripe',
    serverKey: 'stripe',
    name: 'Stripe',
    category: 'data',
    description: 'Customers, invoices, and payment events',
    monogram: 'ST',
    transport: 'http',
    url: 'https://mcp.stripe.com',
    matchTokens: ['stripe', 'mcp.stripe.com'],
  },
];

export function findMatchingInstalledServers(
  app: CatalogApp,
  servers: InstalledMCPServer[],
): InstalledMCPServer[] {
  const keyLower = app.serverKey.toLowerCase();
  const tokens = app.matchTokens.map((t) => t.toLowerCase());
  return servers.filter((srv) => {
    const nameLower = srv.name.toLowerCase();
    if (nameLower === keyLower) return true;
    const hay = [srv.name, srv.url || '', srv.command || '', ...(srv.args || [])]
      .join(' ')
      .toLowerCase();
    return tokens.some((tok) => tok && hay.includes(tok));
  });
}
