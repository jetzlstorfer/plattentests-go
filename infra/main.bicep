// Provisions the PWA, API, and worker jobs into the existing Container Apps
// environment and storage account. See docs/deployment.md for the one-time
// Entra, storage-account, and DNS steps this template does not perform.
targetScope = 'resourceGroup'

@description('Region for the API, jobs, and identities.')
param location string = resourceGroup().location

@description('Existing Container Apps environment.')
param environmentName string = 'managedEnvironment-acaplattentests-8f48'

@description('Existing storage account; it also holds the private Spotify token container.')
param storageAccountName string = 'safplattentests'

@description('Static Web Apps Free is not offered in every region.')
param staticWebAppLocation string = 'westeurope'

param staticWebAppName string = 'swa-plattentests'

@description('Optional PWA custom domain. Add it only after its CNAME points at the Static Web App host.')
param customDomain string = ''

param apiAppName string = 'plattentests-api'
param ingestJobName string = 'plattentests-ingest'
param playlistJobName string = 'plattentests-playlist'

@description('Image tags are normally rolled forward by deploy-backend.yml; pass the current ones when redeploying.')
param apiImage string
param workerImage string

@description('Optional private registry login server pulled with the managed identities; empty for public Docker Hub images.')
param registryServer string = ''

param tenantId string = tenant().tenantId

@description('Client ID of the plattentests-api Entra application that defines the playlist.create scope.')
param apiClientId string

@description('Exact PWA origins (no trailing slash) for API and Blob CORS.')
param pwaOrigins array

@description('Comma-separated Entra object IDs (preferred) or principal names allowed to create playlists.')
param playlistAllowedUsers string

param playlistIdTest string
param playlistIdProd string
param spotifyClientId string

@secure()
param spotifyClientSecret string

param tokenContainer string = 'token'
param tokenFile string

param ingestCron string = '0 */6 * * *'

var snapshotContainerName = 'snapshots'
var runsContainerName = 'runs'
var playlistQueueName = 'playlist-runs'
var roles = {
  acrPull: '7f951dda-4ed3-4680-a7ca-43fe172d538d'
  blobContributor: 'ba92f5b4-2d11-453d-a403-e96b0029c9fe'
  blobReader: '2a2b9908-6ea1-4ae2-8e65-a410df84e7d1'
  queueProcessor: '8a0f0c08-91a1-4084-bc3d-661d67233fed'
  queueReader: '19e7f393-937e-4f77-808e-94535e297925'
  queueSender: 'c6a89b2d-59bc-44d0-9896-0f6e12d7b80a'
}
var smallContainer = {
  cpu: json('0.25')
  memory: '0.5Gi'
}

resource environment 'Microsoft.App/managedEnvironments@2025-01-01' existing = {
  name: environmentName
}

resource storage 'Microsoft.Storage/storageAccounts@2024-01-01' existing = {
  name: storageAccountName
}

resource registry 'Microsoft.ContainerRegistry/registries@2023-07-01' existing = if (!empty(registryServer)) {
  name: empty(registryServer) ? 'none' : split(registryServer, '.')[0]
}

resource blobService 'Microsoft.Storage/storageAccounts/blobServices@2024-01-01' = {
  parent: storage
  name: 'default'
  properties: {
    cors: {
      corsRules: [
        {
          allowedOrigins: pwaOrigins
          allowedMethods: ['GET', 'HEAD', 'OPTIONS']
          allowedHeaders: ['*']
          exposedHeaders: ['ETag', 'Content-Length', 'Content-Type', 'Last-Modified']
          maxAgeInSeconds: 3600
        }
      ]
    }
  }
}

// Anonymous blob reads (no listing) let the PWA load snapshots without waking the API.
resource snapshotContainer 'Microsoft.Storage/storageAccounts/blobServices/containers@2024-01-01' = {
  parent: blobService
  name: snapshotContainerName
  properties: {
    publicAccess: 'Blob'
  }
}

resource runsContainer 'Microsoft.Storage/storageAccounts/blobServices/containers@2024-01-01' = {
  parent: blobService
  name: runsContainerName
  properties: {
    publicAccess: 'None'
  }
}

resource queueService 'Microsoft.Storage/storageAccounts/queueServices@2024-01-01' existing = {
  parent: storage
  name: 'default'
}

resource playlistQueue 'Microsoft.Storage/storageAccounts/queueServices/queues@2024-01-01' = {
  parent: queueService
  name: playlistQueueName
}

resource apiIdentity 'Microsoft.ManagedIdentity/userAssignedIdentities@2023-01-31' = {
  name: 'id-${apiAppName}'
  location: location
}

resource ingestIdentity 'Microsoft.ManagedIdentity/userAssignedIdentities@2023-01-31' = {
  name: 'id-${ingestJobName}'
  location: location
}

resource playlistIdentity 'Microsoft.ManagedIdentity/userAssignedIdentities@2023-01-31' = {
  name: 'id-${playlistJobName}'
  location: location
}

resource apiSnapshotRead 'Microsoft.Authorization/roleAssignments@2022-04-01' = {
  scope: snapshotContainer
  name: guid(snapshotContainer.id, apiIdentity.id, roles.blobReader)
  properties: {
    principalId: apiIdentity.properties.principalId
    principalType: 'ServicePrincipal'
    roleDefinitionId: subscriptionResourceId('Microsoft.Authorization/roleDefinitions', roles.blobReader)
  }
}

resource apiRunsWrite 'Microsoft.Authorization/roleAssignments@2022-04-01' = {
  scope: runsContainer
  name: guid(runsContainer.id, apiIdentity.id, roles.blobContributor)
  properties: {
    principalId: apiIdentity.properties.principalId
    principalType: 'ServicePrincipal'
    roleDefinitionId: subscriptionResourceId('Microsoft.Authorization/roleDefinitions', roles.blobContributor)
  }
}

resource apiQueueSend 'Microsoft.Authorization/roleAssignments@2022-04-01' = {
  scope: playlistQueue
  name: guid(playlistQueue.id, apiIdentity.id, roles.queueSender)
  properties: {
    principalId: apiIdentity.properties.principalId
    principalType: 'ServicePrincipal'
    roleDefinitionId: subscriptionResourceId('Microsoft.Authorization/roleDefinitions', roles.queueSender)
  }
}

resource ingestSnapshotWrite 'Microsoft.Authorization/roleAssignments@2022-04-01' = {
  scope: snapshotContainer
  name: guid(snapshotContainer.id, ingestIdentity.id, roles.blobContributor)
  properties: {
    principalId: ingestIdentity.properties.principalId
    principalType: 'ServicePrincipal'
    roleDefinitionId: subscriptionResourceId('Microsoft.Authorization/roleDefinitions', roles.blobContributor)
  }
}

resource playlistSnapshotWrite 'Microsoft.Authorization/roleAssignments@2022-04-01' = {
  scope: snapshotContainer
  name: guid(snapshotContainer.id, playlistIdentity.id, roles.blobContributor)
  properties: {
    principalId: playlistIdentity.properties.principalId
    principalType: 'ServicePrincipal'
    roleDefinitionId: subscriptionResourceId('Microsoft.Authorization/roleDefinitions', roles.blobContributor)
  }
}

resource playlistRunsWrite 'Microsoft.Authorization/roleAssignments@2022-04-01' = {
  scope: runsContainer
  name: guid(runsContainer.id, playlistIdentity.id, roles.blobContributor)
  properties: {
    principalId: playlistIdentity.properties.principalId
    principalType: 'ServicePrincipal'
    roleDefinitionId: subscriptionResourceId('Microsoft.Authorization/roleDefinitions', roles.blobContributor)
  }
}

resource playlistQueueProcess 'Microsoft.Authorization/roleAssignments@2022-04-01' = {
  scope: playlistQueue
  name: guid(playlistQueue.id, playlistIdentity.id, roles.queueProcessor)
  properties: {
    principalId: playlistIdentity.properties.principalId
    principalType: 'ServicePrincipal'
    roleDefinitionId: subscriptionResourceId('Microsoft.Authorization/roleDefinitions', roles.queueProcessor)
  }
}

// The KEDA queue scaler reads the queue length with the job identity.
resource playlistQueueRead 'Microsoft.Authorization/roleAssignments@2022-04-01' = {
  scope: playlistQueue
  name: guid(playlistQueue.id, playlistIdentity.id, roles.queueReader)
  properties: {
    principalId: playlistIdentity.properties.principalId
    principalType: 'ServicePrincipal'
    roleDefinitionId: subscriptionResourceId('Microsoft.Authorization/roleDefinitions', roles.queueReader)
  }
}

resource apiRegistryPull 'Microsoft.Authorization/roleAssignments@2022-04-01' = if (!empty(registryServer)) {
  scope: registry
  name: guid(registry.id, apiIdentity.id, roles.acrPull)
  properties: {
    principalId: apiIdentity.properties.principalId
    principalType: 'ServicePrincipal'
    roleDefinitionId: subscriptionResourceId('Microsoft.Authorization/roleDefinitions', roles.acrPull)
  }
}

resource ingestRegistryPull 'Microsoft.Authorization/roleAssignments@2022-04-01' = if (!empty(registryServer)) {
  scope: registry
  name: guid(registry.id, ingestIdentity.id, roles.acrPull)
  properties: {
    principalId: ingestIdentity.properties.principalId
    principalType: 'ServicePrincipal'
    roleDefinitionId: subscriptionResourceId('Microsoft.Authorization/roleDefinitions', roles.acrPull)
  }
}

resource playlistRegistryPull 'Microsoft.Authorization/roleAssignments@2022-04-01' = if (!empty(registryServer)) {
  scope: registry
  name: guid(registry.id, playlistIdentity.id, roles.acrPull)
  properties: {
    principalId: playlistIdentity.properties.principalId
    principalType: 'ServicePrincipal'
    roleDefinitionId: subscriptionResourceId('Microsoft.Authorization/roleDefinitions', roles.acrPull)
  }
}

resource api 'Microsoft.App/containerApps@2025-01-01' = {
  name: apiAppName
  location: location
  identity: {
    type: 'UserAssigned'
    userAssignedIdentities: {
      '${apiIdentity.id}': {}
    }
  }
  properties: {
    environmentId: environment.id
    configuration: {
      activeRevisionsMode: 'Single'
      ingress: {
        external: true
        targetPort: 8080
        transport: 'auto'
        allowInsecure: false
      }
      registries: empty(registryServer) ? [] : [
        {
          server: registryServer
          identity: apiIdentity.id
        }
      ]
    }
    template: {
      containers: [
        {
          name: 'api'
          image: apiImage
          resources: smallContainer
          env: [
            { name: 'AZURE_CLIENT_ID', value: apiIdentity.properties.clientId }
            { name: 'AZ_ACCOUNT', value: storage.name }
            { name: 'SNAPSHOT_CONTAINER', value: snapshotContainerName }
            { name: 'RUNS_CONTAINER', value: runsContainerName }
            { name: 'PLAYLIST_QUEUE', value: playlistQueueName }
            { name: 'PLAYLIST_ALLOWED_USERS', value: playlistAllowedUsers }
            { name: 'PWA_ORIGIN', value: join(pwaOrigins, ',') }
            { name: 'PORT', value: '8080' }
          ]
          probes: [
            {
              type: 'Readiness'
              httpGet: {
                path: '/healthz'
                port: 8080
              }
              initialDelaySeconds: 1
              periodSeconds: 10
            }
          ]
        }
      ]
      scale: {
        minReplicas: 0
        maxReplicas: 1
      }
    }
  }
  dependsOn: [
    apiRegistryPull
  ]
}

// Easy Auth validates bearer tokens and injects X-MS-CLIENT-PRINCIPAL-ID/-NAME.
// Anonymous requests still reach public reads and CORS preflight; the API
// itself rejects playlist writes without a validated principal.
resource apiAuth 'Microsoft.App/containerApps/authConfigs@2025-01-01' = {
  parent: api
  name: 'current'
  properties: {
    platform: {
      enabled: true
    }
    globalValidation: {
      unauthenticatedClientAction: 'AllowAnonymous'
    }
    identityProviders: {
      azureActiveDirectory: {
        enabled: true
        registration: {
          clientId: apiClientId
          openIdIssuer: '${az.environment().authentication.loginEndpoint}${tenantId}/v2.0'
        }
        validation: {
          allowedAudiences: [
            'api://${apiClientId}'
            apiClientId
          ]
        }
      }
    }
  }
}

resource ingestJob 'Microsoft.App/jobs@2025-01-01' = {
  name: ingestJobName
  location: location
  identity: {
    type: 'UserAssigned'
    userAssignedIdentities: {
      '${ingestIdentity.id}': {}
    }
  }
  properties: {
    environmentId: environment.id
    configuration: {
      triggerType: 'Schedule'
      replicaTimeout: 600
      replicaRetryLimit: 1
      scheduleTriggerConfig: {
        cronExpression: ingestCron
        parallelism: 1
        replicaCompletionCount: 1
      }
      registries: empty(registryServer) ? [] : [
        {
          server: registryServer
          identity: ingestIdentity.id
        }
      ]
    }
    template: {
      containers: [
        {
          name: 'ingest'
          image: workerImage
          resources: smallContainer
          env: [
            { name: 'WORKER_TASK', value: 'ingest' }
            { name: 'AZURE_CLIENT_ID', value: ingestIdentity.properties.clientId }
            { name: 'AZ_ACCOUNT', value: storage.name }
            { name: 'SNAPSHOT_CONTAINER', value: snapshotContainerName }
          ]
        }
      ]
    }
  }
  dependsOn: [
    ingestRegistryPull
  ]
}

resource playlistJob 'Microsoft.App/jobs@2025-01-01' = {
  name: playlistJobName
  location: location
  identity: {
    type: 'UserAssigned'
    userAssignedIdentities: {
      '${playlistIdentity.id}': {}
    }
  }
  properties: {
    environmentId: environment.id
    configuration: {
      triggerType: 'Event'
      // Longer than the worker's 20-minute run limit, shorter than the queue visibility timeout.
      replicaTimeout: 1500
      replicaRetryLimit: 0
      eventTriggerConfig: {
        parallelism: 1
        replicaCompletionCount: 1
        scale: {
          minExecutions: 0
          maxExecutions: 1
          pollingInterval: 15
          rules: [
            {
              name: 'playlist-queue'
              type: 'azure-queue'
              metadata: {
                accountName: storage.name
                queueName: playlistQueueName
                queueLength: '1'
              }
              identity: playlistIdentity.id
            }
          ]
        }
      }
      secrets: [
        {
          name: 'spotify-secret'
          value: spotifyClientSecret
        }
        {
          // The legacy Spotify token blob is still read with the account key.
          name: 'token-storage-key'
          value: storage.listKeys().keys[0].value
        }
      ]
      registries: empty(registryServer) ? [] : [
        {
          server: registryServer
          identity: playlistIdentity.id
        }
      ]
    }
    template: {
      containers: [
        {
          name: 'playlist'
          image: workerImage
          resources: smallContainer
          env: [
            { name: 'WORKER_TASK', value: 'playlist' }
            { name: 'AZURE_CLIENT_ID', value: playlistIdentity.properties.clientId }
            { name: 'AZ_ACCOUNT', value: storage.name }
            { name: 'SNAPSHOT_CONTAINER', value: snapshotContainerName }
            { name: 'RUNS_CONTAINER', value: runsContainerName }
            { name: 'PLAYLIST_QUEUE', value: playlistQueueName }
            { name: 'PLAYLIST_ID', value: playlistIdTest }
            { name: 'PLAYLIST_ID_PROD', value: playlistIdProd }
            { name: 'SPOTIFY_ID', value: spotifyClientId }
            { name: 'SPOTIFY_SECRET', secretRef: 'spotify-secret' }
            { name: 'AZ_CONTAINER', value: tokenContainer }
            { name: 'AZ_KEY', secretRef: 'token-storage-key' }
            { name: 'TOKEN_FILE', value: tokenFile }
          ]
        }
      ]
    }
  }
  dependsOn: [
    playlistRegistryPull
  ]
}

resource staticWebApp 'Microsoft.Web/staticSites@2024-04-01' = {
  name: staticWebAppName
  location: staticWebAppLocation
  sku: {
    name: 'Free'
    tier: 'Free'
  }
  properties: {}
}

resource staticWebAppDomain 'Microsoft.Web/staticSites/customDomains@2024-04-01' = if (!empty(customDomain)) {
  parent: staticWebApp
  name: empty(customDomain) ? 'none' : customDomain
  properties: {
    validationMethod: 'cname-delegation'
  }
}

output apiBaseUrl string = 'https://${api.properties.configuration.ingress.fqdn}'
output staticWebAppHost string = staticWebApp.properties.defaultHostname
output snapshotBaseUrl string = '${storage.properties.primaryEndpoints.blob}${snapshotContainerName}'
