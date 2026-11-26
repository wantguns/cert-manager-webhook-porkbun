# cert-manager-webhook-porkbun

cert-manager DNS01 solver for Porkbun.

## Usage

Pick a group name you control, such as `acme.example.com`. It must match
in the webhook's `GROUP_NAME`, the APIService and its ClusterRole, and
the issuer's `groupName`. Replace `acme.example.com` below, and set the
image tag to a
[release](https://github.com/wantguns/cert-manager-webhook-porkbun/releases).

```yaml
---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: porkbun-webhook
  namespace: cert-manager
---
# Subject: cert-manager's service account.
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: porkbun-webhook:domain-solver
rules:
  - apiGroups: ["acme.example.com"]
    resources: ["*"]
    verbs: ["create"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: porkbun-webhook:domain-solver
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: porkbun-webhook:domain-solver
subjects:
  - kind: ServiceAccount
    name: cert-manager
    namespace: cert-manager
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: porkbun-webhook:auth-delegator
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: system:auth-delegator
subjects:
  - kind: ServiceAccount
    name: porkbun-webhook
    namespace: cert-manager
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: porkbun-webhook:authentication-reader
  namespace: kube-system
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: extension-apiserver-authentication-reader
subjects:
  - kind: ServiceAccount
    name: porkbun-webhook
    namespace: cert-manager
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: porkbun-webhook:flowcontrol-reader
rules:
  - apiGroups: ["flowcontrol.apiserver.k8s.io"]
    resources: ["prioritylevelconfigurations", "flowschemas"]
    verbs: ["list", "watch"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: porkbun-webhook:flowcontrol-reader
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: porkbun-webhook:flowcontrol-reader
subjects:
  - kind: ServiceAccount
    name: porkbun-webhook
    namespace: cert-manager
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: porkbun-webhook:secret-reader
  namespace: cert-manager
rules:
  - apiGroups: [""]
    resources: ["secrets"]
    resourceNames: ["porkbun"]
    verbs: ["get"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: porkbun-webhook:secret-reader
  namespace: cert-manager
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: porkbun-webhook:secret-reader
subjects:
  - kind: ServiceAccount
    name: porkbun-webhook
    namespace: cert-manager
---
apiVersion: cert-manager.io/v1
kind: Issuer
metadata:
  name: porkbun-webhook-selfsigned
  namespace: cert-manager
spec:
  selfSigned: {}
---
apiVersion: cert-manager.io/v1
kind: Certificate
metadata:
  name: porkbun-webhook-ca
  namespace: cert-manager
spec:
  secretName: porkbun-webhook-ca
  commonName: porkbun-webhook-ca
  isCA: true
  duration: 43800h
  issuerRef:
    name: porkbun-webhook-selfsigned
---
apiVersion: cert-manager.io/v1
kind: Issuer
metadata:
  name: porkbun-webhook-ca
  namespace: cert-manager
spec:
  ca:
    secretName: porkbun-webhook-ca
---
apiVersion: cert-manager.io/v1
kind: Certificate
metadata:
  name: porkbun-webhook-tls
  namespace: cert-manager
spec:
  secretName: porkbun-webhook-tls
  duration: 8760h
  dnsNames:
    - porkbun-webhook.cert-manager.svc
  issuerRef:
    name: porkbun-webhook-ca
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: porkbun-webhook
  namespace: cert-manager
spec:
  replicas: 1
  selector:
    matchLabels:
      app: porkbun-webhook
  template:
    metadata:
      labels:
        app: porkbun-webhook
    spec:
      serviceAccountName: porkbun-webhook
      containers:
        - name: webhook
          image: ghcr.io/wantguns/cert-manager-webhook-porkbun:v0.0.1
          args:
            - --secure-port=8443
            - --tls-cert-file=/tls/tls.crt
            - --tls-private-key-file=/tls/tls.key
          env:
            - name: GROUP_NAME
              value: acme.example.com
          ports:
            - name: https
              containerPort: 8443
          readinessProbe:
            httpGet:
              scheme: HTTPS
              path: /healthz
              port: https
          livenessProbe:
            httpGet:
              scheme: HTTPS
              path: /healthz
              port: https
          securityContext:
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
            capabilities:
              drop: ["ALL"]
          volumeMounts:
            - name: tls
              mountPath: /tls
              readOnly: true
      securityContext:
        runAsNonRoot: true
        seccompProfile:
          type: RuntimeDefault
      volumes:
        - name: tls
          secret:
            secretName: porkbun-webhook-tls
---
apiVersion: v1
kind: Service
metadata:
  name: porkbun-webhook
  namespace: cert-manager
spec:
  selector:
    app: porkbun-webhook
  ports:
    - name: https
      port: 443
      targetPort: https
---
apiVersion: apiregistration.k8s.io/v1
kind: APIService
metadata:
  name: v1alpha1.acme.example.com
  annotations:
    cert-manager.io/inject-ca-from: cert-manager/porkbun-webhook-tls
spec:
  group: acme.example.com
  version: v1alpha1
  groupPriorityMinimum: 1000
  versionPriority: 15
  service:
    name: porkbun-webhook
    namespace: cert-manager
```

Create a Porkbun API key, enable API access on each domain, and store
the keys in `cert-manager`:

```sh
kubectl -n cert-manager create secret generic porkbun \
  --from-literal=PORKBUN_API_KEY=pk1_... \
  --from-literal=PORKBUN_SECRET_KEY=sk1_...
```

```yaml
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata:
  name: letsencrypt
spec:
  acme:
    server: https://acme-v02.api.letsencrypt.org/directory
    email: you@example.com
    privateKeySecretRef:
      name: letsencrypt-account-key
    solvers:
      - dns01:
          webhook:
            groupName: acme.example.com
            solverName: porkbun
            config:
              apiKeySecretRef:
                name: porkbun
                key: PORKBUN_API_KEY
              secretKeySecretRef:
                name: porkbun
                key: PORKBUN_SECRET_KEY
```
