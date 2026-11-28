use decibel_rpc_core::*;
use serde_json::json;
use tokio::sync::mpsc;

#[test]
fn names() {
    assert_eq!(pretty_process_name("/home/x/.steam/valheim.x86_64"), "Valheim");
    assert_eq!(pretty_process_name(r"C:\Games\Minecraft-Launcher.exe"), "Minecraft Launcher");
    assert_eq!(pretty_process_name("hollow_knight"), "Hollow Knight");
}

#[cfg(unix)]
#[tokio::test(flavor = "multi_thread")]
async fn a_game_sets_and_clears_activity() {
    let dir = std::env::temp_dir().join(format!("rpc-test-{}", std::process::id()));
    std::fs::create_dir_all(&dir).unwrap();
    // A stale file in slot 0 is replaced; something listening in slot 0 would be skipped.
    std::fs::write(dir.join("discord-ipc-0"), b"").unwrap();
    let (tx, mut rx) = mpsc::unbounded_channel();
    let l0 = listen(dir.clone(), tx).await.unwrap();
    assert_eq!(l0.name, "discord-ipc-0");
    let (tx2, _rx2) = mpsc::unbounded_channel();
    let l1 = listen(dir.clone(), tx2).await.unwrap();
    assert_eq!(l1.name, "discord-ipc-1", "slot 0 is busy now");
    drop(l1);
    assert!(!dir.join("discord-ipc-1").exists(), "stopping removes the socket");

    let mut c = tokio::net::UnixStream::connect(dir.join("discord-ipc-0")).await.unwrap();
    write_frame(&mut c, 0, &json!({ "v": 1, "client_id": "1234" })).await.unwrap();
    let (op, ready) = read_frame(&mut c).await.unwrap();
    assert_eq!((op, ready["evt"].as_str()), (1, Some("READY")));
    write_frame(&mut c, 1, &json!({ "cmd": "SET_ACTIVITY", "nonce": "n1", "args": { "pid": std::process::id(), "activity": { "details": "In a match", "state": "2 of 4", "party": { "size": [2, 4] } } } })).await.unwrap();
    let (_, echo) = read_frame(&mut c).await.unwrap();
    assert_eq!(echo["nonce"], "n1");
    assert_eq!(echo["data"]["details"], "In a match");
    let u = rx.recv().await.unwrap();
    assert_eq!(u.client_id, "1234");
    assert!(!u.name.is_empty(), "named after the process");
    assert_eq!(u.activity.as_ref().unwrap()["state"], "2 of 4");
    // Ping works; then the game quits: the activity is cleared.
    write_frame(&mut c, 3, &json!({ "x": 1 })).await.unwrap();
    assert_eq!(read_frame(&mut c).await.unwrap().0, 4);
    drop(c);
    let gone = tokio::time::timeout(std::time::Duration::from_secs(2), rx.recv()).await.unwrap().unwrap();
    assert!(gone.activity.is_none());
    std::fs::remove_dir_all(&dir).ok();
}

#[tokio::test]
async fn oversized_frames_hang_up() {
    let (a, mut b) = tokio::io::duplex(1 << 20);
    let (tx, mut rx) = mpsc::unbounded_channel();
    let h = tokio::spawn(serve(a, tx));
    use tokio::io::AsyncWriteExt;
    b.write_all(&1u32.to_le_bytes()).await.unwrap();
    b.write_all(&(10_000_000u32).to_le_bytes()).await.unwrap();
    h.await.unwrap();
    assert!(rx.try_recv().is_err());
}

#[cfg(unix)]
#[tokio::test(flavor = "multi_thread")]
async fn presence_skips_decibel_and_talks_to_discord() {
    use decibel_rpc_core::presence::Presence;
    let dir = std::env::temp_dir().join(format!("rpc-presence-{}", std::process::id()));
    let _ = std::fs::remove_dir_all(&dir);
    std::fs::create_dir_all(&dir).unwrap();
    // Our own listener in slot 0 must not be mistaken for Discord.
    let (tx, _rx) = mpsc::unbounded_channel();
    let _own = listen(dir.clone(), tx).await.unwrap();
    assert!(Presence::connect("42", &[dir.clone()]).await.is_err(), "only Decibel listening: no Discord");
    // A fake Discord in the flatpak folder, slot 0.
    let fdir = dir.join("app/com.discordapp.Discord");
    std::fs::create_dir_all(&fdir).unwrap();
    let l = tokio::net::UnixListener::bind(fdir.join("discord-ipc-0")).unwrap();
    let (got_tx, mut got_rx) = mpsc::unbounded_channel();
    tokio::spawn(async move {
        let (mut s, _) = l.accept().await.unwrap();
        let (_, hello) = read_frame(&mut s).await.unwrap();
        assert_eq!(hello["client_id"], "42");
        write_frame(&mut s, 1, &json!({ "cmd": "DISPATCH", "evt": "READY", "data": { "v": 1, "user": { "id": "12345", "username": "max" } } })).await.unwrap();
        while let Ok((_, f)) = read_frame(&mut s).await {
            got_tx.send(f.clone()).unwrap();
            write_frame(&mut s, 1, &json!({ "cmd": "SET_ACTIVITY", "data": f["args"]["activity"], "evt": null, "nonce": f["nonce"] })).await.unwrap();
        }
    });
    let mut p = Presence::connect("42", &[dir.clone()]).await.expect("finds the fake Discord");
    p.set(Some(json!({ "details": "In voice", "state": "on Decibel" }))).await.unwrap();
    let f = got_rx.recv().await.unwrap();
    assert_eq!(f["cmd"], "SET_ACTIVITY");
    assert_eq!(f["args"]["activity"]["details"], "In voice");
    assert_eq!(f["args"]["pid"], std::process::id());
    p.set(None).await.unwrap();
    assert!(got_rx.recv().await.unwrap()["args"]["activity"].is_null());
    let _ = std::fs::remove_dir_all(&dir);
}
