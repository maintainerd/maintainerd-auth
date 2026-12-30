import json,re,collections as C
X=json.load(open('sel.json')) if __import__('os').path.exists('sel.json') else []
OUT={'netiq','teleport','vault','cloudfoundry-uaa','adfs','entra','lldap','glewlwyd','onelogin'}  # not the same kind of product, or closed products without a described cause; kept only when they name one of our protocols
K=[ # attack class id, feature, regex
('OAU-REDIRECT','oauth',r'redirect_?(uri|url)|redirect uri|open redirect|return_?(to|url)|callback url|post_logout|relaystate|unvalidated redirect'),
('OAU-CODE','oauth',r'authorization code|auth(orization)? codes?\b|code (reuse|injection|interception|replay)|code_challenge|\bpkce\b|code_verifier|downgrade'),
('OAU-STATE','oauth',r'\bstate\b (param|valid|check|value|cookie)|missing state|oauth state|login csrf|session fixation.*oauth|\bnonce\b'),
('OAU-CLIENTAUTH','oauth',r'client[_ ](secret|authentication|assertion|credentials)|private_key_jwt|public client|confidential client'),
('OAU-SCOPE','oauth',r'\bscopes?\b.*(escalat|bypass|check|enforc|restrict|broader|valid)|consent'),
('OAU-REFRESH','oauth',r'refresh token|offline[_ ](token|session|access)|token (rotation|reuse|revocation)|revoked? (token|session)|revocation|introspect'),
('OAU-DEVICE','oauth',r'device (code|authori[sz]ation|flow|grant)|\bciba\b|backchannel authentication'),
('OAU-EXCHANGE','oauth',r'token[- ]exchange|impersonat\w+ .*token|jwt.?bearer|authorization grant'),
('OAU-DCR','oauth',r'dynamic client|client registration|registration access token|sector_identifier|jwks_uri|request_uri|request object|\bpar\b|pushed authorization'),
('OAU-DPOP','oauth',r'\bdpop\b|proof.of.possession|sender.constrained|\bcnf\b|mtls|holder.of.key|x5t'),
('JWT-ALG','jwt',r'algorithm confusion|alg(orithm)?[" ]*(:|=|header|none|field)|none algorithm|"none"|\'none\'|key confusion|hmac.*public key|signature (verif|valid|bypass|check|strip|wrap)|unsigned|forge[ds]? .*(token|jwt)|verif\w* .*signature'),
('JWT-CLAIMS','jwt',r'audience|\baud\b|\biss(uer)?\b|\bexp(iration|ired|iry)?\b.*(token|jwt|claim)|claims?\b|\bkid\b|\bjku\b|\bx5u\b|\bjwk\b|\btyp\b'),
('JWT-KEY','jwt',r'hard-?coded.*(secret|key|jwt)|default (jwt|secret|signing|key)|weak (secret|key)|static (jwt|key|secret)|predictable (secret|token)|private key|signing key|jwt secret'),
('JWT-DOS','jwt',r'(jwe|jwt|jose|token|deflate|pbes2).*(denial of service|memory|cpu|resource exhaustion|bomb|decompress)|decompress'),
('SAML-SIG','saml',r'saml.*(signature|assertion|wrapp|canonical|comment|parser|xml|unsigned|sign)|xsw|xml signature'),
('SAML-XML','saml',r'\bxxe\b|xml external|entity expansion|\bdtd\b|xslt'),
('SAML-COND','saml',r'saml.*(audience|recipient|destination|replay|inresponseto|notonorafter|expire|condition|logout|issuer)'),
('FED-LINK','federation',r'(link|merge|match|broker|federat|social|external|upstream|provider).*(account|e-?mail|identity|user)|unverified e-?mail|email_verified|account linking|\bbroker|identity provider|\bidp\b'),
('MFA-BYPASS','mfa',r'(bypass|skip|circumvent|without).*(mfa|2fa|two-?factor|multi-?factor|otp|second factor|webauthn|step-?up|acr|passkey)|(mfa|2fa|two-?factor|multi-?factor|otp|step-?up|second factor).*(bypass|skip|circumvent|not enforc|not require|missing)'),
('MFA-BRUTE','mfa',r'(otp|totp|2fa|mfa|code|pin|passcode).*(brute|rate|guess|attempt|reuse|replay|expire|entropy|predict)|brute.*(otp|code)'),
('MFA-WEBAUTHN','mfa',r'webauthn|passkey|fido'),
('PWD-RESET','password',r'password (reset|recover)|reset (password|token|link|code)|forgot|recovery (code|link|token|flow)|magic.?link|host header|x-forwarded-host|poison'),
('PWD-BRUTE','password',r'brute.?force|credential stuffing|rate.?limit|lockout|excessive authentication|throttl'),
('PWD-ENUM','password',r'enumerat|user existence|valid usernames?|timing|observable (response|discrep|timing)|discrepanc'),
('PWD-STORE','password',r'password.*(hash|bcrypt|plaintext|clear.?text|stored|truncat|72)|weak hash|argon|pbkdf2'),
('SES-FIX','session',r'session fixation|session id|session token|session (hijack|invalid|expir|not (terminated|invalidated|destroyed))|insufficient session|logout|log out|sign.?out|remember.?me|cookie'),
('SES-CSRF','session',r'\bcsrf\b|cross-?site request|samesite|clickjack|frame'),
('AUTHZ-ADMIN','authorization',r'privilege|missing authori[sz]ation|improper authori[sz]ation|incorrect authori[sz]ation|broken access|insufficient permission|role|permission|admin (api|console|role)|escalat|access control|\bidor\b|insecure direct|unauthori[sz]ed'),
('AUTHZ-TENANT','authorization',r'tenan|cross-?realm|another realm|other realm|cross-?org|another organi[sz]ation|other organi[sz]ation|organi[sz]ation'),
('ACC-REG','accounts',r'(self-?)?regist(er|ration)|sign-?up|invit(e|ation)|e-?mail (verif|change|address)|verif\w+ e-?mail|homograph|unicode|normali[sz]|case[- ]insensitiv|username'),
('WEB-XSS','web',r'\bxss\b|cross-?site scripting|script injection|html injection|javascript:|inject arbitrary (web|html|script|javascript)'),
('WEB-SSRF','web',r'\bssrf\b|server-?side request'),
('WEB-SQLI','web',r'sql injection|\bsqli\b|nosql|ldap injection|ldap filter'),
('WEB-RCE','web',r'remote code|command injection|arbitrary code|code execution|template injection|\bssti\b|deserial|prototype pollution|sandbox|\bspel\b|expression'),
('WEB-PATH','web',r'path traversal|directory traversal|local file|arbitrary file|file (read|upload|inclusion)|\.\./|encoded'),
('WEB-HEADER','web',r'crlf|header injection|response splitting|smuggl|cache|\bcors\b|x-forwarded|host header|proxy header'),
('DOS','platform',r'denial.of.service|\bdos\b|resource exhaustion|memory exhaustion|infinite loop|crash|panic|out.of.memory|redos|uncontrolled resource|excessive'),
('INFO-LOG','platform',r'log(s|ged|ging)?\b.*(password|token|secret|credential|sensitive)|(password|token|secret|credential|sensitive).*\blog(s|ged|file|ging)?\b|sensitive information|information (disclos|expos|leak)|exposure of|leak'),
('PLT-TLS','platform',r'\btls\b|certificate|mitm|man-in-the-middle|hostname verif'),
('PLT-DEFAULT','platform',r'default (credential|password|admin|config|account)|debug|setup|initial|install|bootstrap|unauthenticated'),
]
K=[(a,f,re.compile(r,re.I)) for a,f,r in K]
def rel(x):
    p=set(x['peer'])
    if x['lib'] or p-OUT: return True
    return bool(p and set(x['terms'])&{'saml','oidc','oauth','jwt','webauthn','mfa','dpop'})
if __name__=='__main__':
    n=C.Counter(); un=[]
    A=[x for x in X if rel(x)]; B=[x for x in X if not rel(x)]
    for x in A:
        s=x['title']+' '+x['desc']; x['cls']=[a for a,f,r in K if r.search(s)]
        for a in x['cls']: n[a]+=1
        if not x['cls']: un.append(x)
    print('A',len(A),'B',len(B),'unclassified',len(un)); print(n.most_common())
    for x in un[:60]: print(x['id'],x['aff'][:1],(x['title'] or x['desc'])[:110])
    json.dump(A,open('A.json','w')); json.dump(B,open('B.json','w'))
