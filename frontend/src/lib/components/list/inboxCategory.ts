// Which card of the "by sender" grouping a conversation belongs to. Only the
// header fields of the row are read, never the message text.
import { domainHas } from './domainHas'

export type InboxCategory = 'people' | 'notifications' | 'news' | 'commercial'

export interface CategorizedRow {
  /** Set for newly synced mail, from its real RFC/IMAP headers. */
  inboxCategory?: string
  participants?: { name?: string; email?: string }[]
  subject?: string
  snippet?: string
}

const AUTOMATED_MAILBOX_NAMES = [
  // Replies, system mail and mail transport.
  'noreply', 'donotreply', 'notreply', 'autoreply', 'automaticreply',
  'auto', 'automatic', 'automated', 'automacao', 'automatico', 'automatica',
  'system', 'sistema', 'mailer', 'mailbot', 'bot', 'robot', 'daemon',
  'postmaster', 'bounce', 'bounces', 'returnpath',
  // Notifications, lists and editorial/marketing mail.
  'notification', 'notifications', 'notificacao', 'notificacoes', 'alert',
  'alerts', 'aviso', 'avisos', 'update', 'updates', 'newsletter', 'news',
  'digest', 'mailinglist', 'broadcast', 'bulk', 'marketing', 'campaign',
  'campaigns', 'promo', 'promotions', 'offers', 'deals',
  // Commercial and customer-service addresses.
  'sales', 'vendas', 'commercial', 'comercial', 'service', 'services',
  'support', 'suporte', 'help', 'ajuda', 'atendimento', 'sac', 'contact',
  'contato', 'faleconosco', 'info', 'information', 'comunicacao',
  'relacionamento', 'financeiro', 'billing', 'invoice', 'faturamento',
  'cobranca', 'payment', 'payments', 'pagamento', 'orders', 'order',
  'pedido', 'pedidos', 'shipping', 'delivery', 'entrega', 'account',
  'accounts', 'conta', 'security', 'seguranca', 'verify', 'verification',
  'verificacao', 'transaction', 'transactions', 'transacional',
]

export function inboxCategoryOf(row: CategorizedRow): InboxCategory {
  // Newly synced messages carry a classification inferred from their real
  // RFC/IMAP headers. Keep the old sender heuristic only as a fallback for
  // messages that were already stored before this feature existed.
  const headerCategory = row.inboxCategory
  if (headerCategory === 'news' || headerCategory === 'notifications' || headerCategory === 'commercial') return headerCategory

  const sender = `${row.participants?.[0]?.name ?? ''} ${row.participants?.[0]?.email ?? ''}`.toLowerCase()
  const senderEmail = `${row.participants?.[0]?.email ?? ''}`.toLowerCase()
  const subject = `${row.subject ?? ''} ${row.snippet ?? ''}`.toLowerCase()
  // Only inspect the mailbox name (the part before @), normalised so
  // doNotReply, do-not-reply and do_not_reply all mean the same thing.
  const mailbox = (senderEmail.split('@')[0] ?? '').replace(/[^a-z0-9]/g, '')
  const domain = senderEmail.split('@')[1] ?? ''
  const isAutomatedMailbox = AUTOMATED_MAILBOX_NAMES.some(name =>
    mailbox === name || mailbox.startsWith(name) || mailbox.endsWith(name)
  )

  // Newsletters are determined from the sender address, not from the
  // subject. A commercial subject such as an offer must not turn an order
  // confirmation into "Notícias". The mailbox rules cover names such as
  // deals@ and contato@; domain rules cover shop/news/comunicacao and their
  // common variations.
  if (/(deal|deals|oferta|ofertas|contato|contact|newsletter|news|boletim|informativo|comunicado|comunicados|novidades|promo|promocao|promocoes|offers|conteudo|editorial|imprensa|press|digest|weekly|daily|semanal|diario|community|comunidade)/.test(mailbox) ||
      /(deal|deals|oferta|ofertas|contato|contact|newsletter|news|boletim|informativo|comunicado|novidades|promo|promocao|offers|conteudo|editorial|imprensa|press|digest|community|comunidade)/.test(sender) ||
      /(^|[.-])(shop|shops|store|stores|news|newsletter|noticias|comunicacao|comunicacoes|comunica|marketing|promo|promos|promocao|promocoes|offers|ofertas|deals|blog|blogs|media|mailing|updates|update|digest|conteudo|content|editorial|press|imprensa|community|comunidade|campaign|campaigns)([.-]|$)/.test(domain)) {
    return 'news'
  }

  // These are messages that usually require attention or report a state
  // change: security, sign-in, payment, support ticket and similar events.
  if (domainHas(domain, ['alert', 'alerts', 'notify', 'notification', 'notifications', 'security', 'secure', 'account', 'accounts', 'auth', 'login', 'status', 'support']) ||
      /(google search console|discord|support|mercado pago|google)/.test(sender) ||
      /(alert|security|notification|notifica|confirm|approved|aprovad|cancel|payment|pagamento|pix|login|sign-in|access code|c[oó]digo|ticket|verification|verifica[cç][aã]o)/.test(subject)) {
    return 'notifications'
  }

  // A company address or an automated mailbox is useful to keep separate
  // from actual people, even when its subject is neither a promotion nor an
  // alert. The remaining fallback is intentionally reserved for people.
  if (isAutomatedMailbox ||
      domainHas(domain, ['bank', 'banco', 'finance', 'financial', 'financas', 'pay', 'payment', 'payments', 'billing', 'invoice', 'cobranca', 'insurance', 'seguro', 'health', 'saude', 'travel', 'viagens', 'hotel', 'delivery', 'entrega', 'food', 'market', 'marketplace', 'commerce', 'ecommerce', 'business', 'empresa', 'corp', 'corporate', 'service', 'services']) ||
      /(deals|empresa|empresas|tower|comunica[cç][aã]o|academy|academia|platform|shop|store|business|bank|banco|giga|pandap[eé]|livelo|caixa|tns money|smiles|gopro|vivo)/.test(sender)) {
    return 'commercial'
  }
  return 'people'
}
