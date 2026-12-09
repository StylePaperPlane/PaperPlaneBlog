#[test]
fn committed_contract_matches_rust_types() {
    let committed: serde_json::Value =
        serde_json::from_str(include_str!("../contracts/openapi.json")).unwrap();
    let actual = serde_json::to_value(paperplane_media::http::contract::document()).unwrap();
    assert_eq!(
        committed, actual,
        "regenerate with cargo run --bin export_contract"
    );
}
