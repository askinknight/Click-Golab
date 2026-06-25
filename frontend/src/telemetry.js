import HyperDX from '@hyperdx/browser'

const apiKey = import.meta.env.VITE_CLICKSTACK_INGESTION_API_KEY || '93a8dc9e-8186-4830-bd19-0746d62b71aa'

const collectorUrl = import.meta.env.VITE_CLICKSTACK_COLLECTOR_URL || 'http://192.168.101.2:4318'

const debugEnabled = (import.meta.env.VITE_CLICKSTACK_DEBUG || 'true') === 'true'

let initialized = false

function debugLog(message, payload) {
  if (!debugEnabled) {
    return
  }

  console.info(`[telemetry] ${message}`, payload)
}

export function initTelemetry() {
  if (initialized) {
    debugLog('init skipped because telemetry is already initialized', getTelemetryDebugInfo())
    return
  }

  HyperDX.init({
    apiKey,
    url: collectorUrl,
    service: import.meta.env.VITE_CLICKSTACK_FRONTEND_SERVICE || 'blog-frontend',
    debug: debugEnabled,
    consoleCapture: true,
    advancedNetworkCapture: true,
    maskAllInputs: false,
    tracePropagationTargets: [/localhost:8080/i],
    otelResourceAttributes: {
      'deployment.environment': import.meta.env.VITE_APP_ENV || 'development',
      'service.version': import.meta.env.VITE_APP_VERSION || '1.0.0',
      'app.area': 'frontend',
    },
  })

  initialized = true
  debugLog('HyperDX initialized', getTelemetryDebugInfo())
}

export function setTelemetryUser(user) {
  if (!user) {
    return
  }

  HyperDX.setGlobalAttributes({
    userId: String(user.id),
    userEmail: user.email,
    userName: user.full_name,
    userRole: user.role,
    username: user.username,
  })

  debugLog('attached user metadata to telemetry session', {
    sessionId: getSessionId(),
    userEmail: user.email,
    userRole: user.role,
  })
}

export function trackAction(name, attributes = {}) {
  debugLog(`sending action "${name}"`, {
    sessionId: getSessionId(),
    attributes,
  })
  HyperDX.addAction(name, attributes)
}

export function getSessionId() {
  return HyperDX.getSessionId?.() || ''
}

export function getSessionUrl() {
  return HyperDX.getSessionUrl?.() || ''
}

export function getTelemetryDebugInfo() {
  return {
    initialized,
    debugEnabled,
    collectorUrl,
    service: import.meta.env.VITE_CLICKSTACK_FRONTEND_SERVICE || 'blog-frontend',
    sessionId: getSessionId(),
    sessionUrl: getSessionUrl(),
  }
}

export default HyperDX
