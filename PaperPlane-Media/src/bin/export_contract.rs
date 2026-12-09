fn main() {
    println!(
        "{}",
        paperplane_media::http::contract::document()
            .to_pretty_json()
            .expect("OpenAPI serialization")
    );
}
