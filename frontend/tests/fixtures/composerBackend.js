// A stand-in for the app behind the composer: it keeps drafts, history and
// attachment blobs in memory and writes down every call. A call can be held
// back or made to fail, so a test can choose what happens while one is running.
export function composerBackend({ groups, drafts = {}, nodes = [], currentNodeId = '', answers = {}, omit = [] }) {
  const calls = [], held = new Map(), failing = new Map(), blobs = {}
  const store = { drafts: { ...drafts }, nodes: [...nodes], currentNodeId, blobs }
  let nextDraft = Object.keys(drafts).length + 1
  const copy = value => value === undefined ? undefined : JSON.parse(JSON.stringify(value))

  const does = {
    getAllAccountIdentities: () => copy(groups),
    getIdentities: accountId => copy(groups.find(g => g.account.id === accountId)?.identities || []),
    getAccount: id => copy(groups.find(g => g.account.id === id)?.account || {}),
    saveDraft: (_account, message, id) => {
      const draftId = id || `d${nextDraft++}`
      store.drafts[draftId] = copy(message)
      return { id: draftId, syncStatus: 'pending' }
    },
    deleteDraft: id => { delete store.drafts[id] },
    draftHistoryTree: () => ({ nodes: copy(store.nodes), currentNodeId: store.currentNodeId }),
    draftHistoryState: id => store.nodes.find(n => n.nodeId === id)?.payload || '',
    draftHistoryCheckout: (_key, id) => { store.currentNodeId = id },
    draftHistoryCommitBlobs: (_key, parentId, label, payload) => {
      const nodeId = `n${store.nodes.length + 1}`
      const parent = store.nodes.find(n => n.nodeId === parentId)
      if (parent) parent.preferredChildId = nodeId
      store.nodes.push({ nodeId, parentId, preferredChildId: '', label, payload, createdAt: new Date().toISOString() })
      store.currentNodeId = nodeId
      return nodeId
    },
    clearDraftHistory: () => { store.nodes = []; store.currentNodeId = '' },
    putDraftAttachmentBlob: (name, mime, content) => {
      const hash = `h-${name}`
      blobs[hash] = { hash, name, mime, content, size: atob(content).length }
      return hash
    },
    getDraftAttachmentBlob: hash => {
      if (!blobs[hash]) throw new Error('no such blob')
      return blobs[hash]
    },
    getSendLaterSetup: () => ({ configured: true, viaMailboxService: true, config: {} }),
    listScheduledMessages: () => [],
    scheduleMessage: () => ({ job: { state: 'queued' } }),
    getSMIMECertificateForEmail: () => null, getPGPKeyForEmail: () => null,
    getSMIMESignPolicy: () => 'never', getSMIMEEncryptPolicy: () => 'never',
    getPGPSignPolicy: () => 'never', getPGPEncryptPolicy: () => 'never',
    checkRecipientCerts: emails => Object.fromEntries(emails.map(e => [e, true])),
    checkRecipientPGPKeys: emails => Object.fromEntries(emails.map(e => [e, true])),
    lookupPGPKey: () => '', isFlatpak: () => false, suggestSender: () => null, queuePendingSend: () => 'q1',
    openComposerWindow: () => undefined, sendMessage: () => undefined, moveDraftHistory: () => undefined,
  }

  const api = new Proxy({}, {
    get: (_target, name) => {
      if (typeof name !== 'string' || name === 'then' || omit.includes(name)) return undefined
      return async (...args) => {
        calls.push([name, ...copy(args)])
        const waits = held.get(name)
        // A reply that is late says how things were when it was asked for.
        const early = waits?.reply && does[name](...args)
        if (waits) await new Promise(done => waits.push(done))
        if (early) return early
        if (failing.has(name)) {
          const message = failing.get(name)
          failing.delete(name)
          throw new Error(message)
        }
        if (name in answers) return copy(answers[name])
        return does[name] ? does[name](...args) : []
      }
    },
    has: (_target, name) => !omit.includes(name),
  })

  return {
    api, calls, store,
    of: name => calls.filter(call => call[0] === name).map(call => call.slice(1)),
    hold: name => { if (!held.has(name)) held.set(name, []) },
    holdReply: name => { held.set(name, Object.assign([], { reply: true })) },
    release: name => { const waiting = held.get(name) || []; held.delete(name); waiting.forEach(done => done()) },
    waiting: name => (held.get(name) || []).length,
    fail: (name, message) => failing.set(name, message),
    answer: (name, value) => { answers[name] = value },
  }
}
