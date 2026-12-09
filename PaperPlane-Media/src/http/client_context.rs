use super::ApiError;
use axum::{
    extract::{ConnectInfo, Request, State},
    middleware::Next,
    response::{IntoResponse, Response},
};
use http::HeaderMap;
use std::net::{IpAddr, SocketAddr};

#[derive(Clone)]
pub struct ProxyPolicy {
    pub production: bool,
    pub peers: Vec<IpAddr>,
}
impl ProxyPolicy {
    pub fn client_ip(&self, peer: IpAddr, headers: &HeaderMap) -> Result<IpAddr, ApiError> {
        if !self.production {
            return Ok(peer);
        }
        if !self.peers.contains(&peer) {
            return Err(ApiError::forbidden("untrusted_proxy"));
        }
        headers
            .get("x-media-client-ip")
            .and_then(|v| v.to_str().ok())
            .and_then(|v| v.parse().ok())
            .ok_or_else(|| ApiError::forbidden("missing_proxy_context"))
    }
}
pub async fn require_proxy(
    State(policy): State<ProxyPolicy>,
    request: Request,
    next: Next,
) -> Response {
    if request.uri().path().starts_with("/v2/") {
        let peer = request
            .extensions()
            .get::<ConnectInfo<SocketAddr>>()
            .map(|p| p.0.ip());
        if let Err(error) = peer
            .ok_or_else(|| ApiError::forbidden("missing_peer"))
            .and_then(|peer| policy.client_ip(peer, request.headers()))
        {
            return error.into_response();
        }
    }
    next.run(request).await
}
#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn spoofed_forwarding_headers_are_ignored_or_rejected() {
        let mut headers = HeaderMap::new();
        headers.insert("cf-connecting-ip", "1.2.3.4".parse().unwrap());
        headers.insert("x-media-client-ip", "5.6.7.8".parse().unwrap());
        let peer = "127.0.0.1".parse().unwrap();
        assert_eq!(
            ProxyPolicy {
                production: false,
                peers: vec![]
            }
            .client_ip(peer, &headers)
            .unwrap(),
            peer
        );
        assert!(
            ProxyPolicy {
                production: true,
                peers: vec!["172.30.98.2".parse().unwrap()]
            }
            .client_ip(peer, &headers)
            .is_err()
        );
        assert_eq!(
            ProxyPolicy {
                production: true,
                peers: vec![peer]
            }
            .client_ip(peer, &headers)
            .unwrap(),
            "5.6.7.8".parse::<IpAddr>().unwrap()
        );
    }
}
