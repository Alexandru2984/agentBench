# AgentBench — https://usage.micutu.com
# Loopback Go service on 127.0.0.1:18120. No tunnel-specific rule is needed:
# the existing Cloudflare catch-all reaches this virtual host over local HTTPS.
server {
    listen 443 ssl;
    listen [::]:443 ssl;
    http2 on;
    server_name usage.micutu.com;

    ssl_certificate /etc/letsencrypt/live/usage.micutu.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/usage.micutu.com/privkey.pem;
    include /etc/letsencrypt/options-ssl-nginx.conf;

    client_max_body_size 4m;
    client_header_timeout 15s;
    client_body_timeout 30s;

    location ^~ /.well-known/acme-challenge/ {
        root /var/www/letsencrypt;
        default_type "text/plain";
        try_files $uri =404;
    }

    location ~ /\.(?!well-known) {
        deny all;
        access_log off;
        log_not_found off;
    }

    set $agentbench_origin_allowed $from_cloudflare_origin;
    if ($agentbench_origin_allowed = 0) { return 403; }

    location = /api/v1/live {
        proxy_pass http://127.0.0.1:18120;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header CF-Connecting-IP "";
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 3600s;
        proxy_send_timeout 60s;
        proxy_connect_timeout 5s;
        add_header X-Accel-Buffering no always;
    }

    location /api/ {
        proxy_pass http://127.0.0.1:18120;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header CF-Connecting-IP "";
        proxy_connect_timeout 5s;
        proxy_read_timeout 75s;
        proxy_send_timeout 75s;
        proxy_hide_header Cache-Control;
        add_header Cache-Control "no-store" always;
    }

    location = /healthz {
        proxy_pass http://127.0.0.1:18120;
        proxy_set_header Host $host;
        proxy_connect_timeout 3s;
        proxy_read_timeout 5s;
    }

    location = /readyz {
        proxy_pass http://127.0.0.1:18120;
        proxy_set_header Host $host;
        proxy_connect_timeout 3s;
        proxy_read_timeout 5s;
    }

    location / {
        proxy_pass http://127.0.0.1:18120;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header CF-Connecting-IP "";
        proxy_connect_timeout 5s;
        proxy_read_timeout 30s;
    }

    access_log /var/log/nginx/agentbench.access.log combined_private;
    access_log /var/log/nginx/vhost-access.log vhost_extended;
    error_log /var/log/nginx/agentbench.error.log warn;
}

server {
    listen 80;
    listen [::]:80;
    server_name usage.micutu.com;

    location ^~ /.well-known/acme-challenge/ {
        root /var/www/letsencrypt;
        default_type "text/plain";
        try_files $uri =404;
    }
    location / { return 301 https://$host$request_uri; }
}
