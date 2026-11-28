//! Audio diagnostics (silent): list devices, open the default (or named) output with silence for 2 s
//! and count callbacks. Usage: cargo run --example devices [output-device-name]
use cpal::traits::{DeviceTrait, HostTrait};
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::Arc;

fn main() {
    let host = cpal::default_host();
    println!("host: {:?}", host.id());
    println!("default output: {:?}", host.default_output_device().and_then(|d| d.name().ok()));
    println!("default input: {:?}", host.default_input_device().and_then(|d| d.name().ok()));
    let d = decibel_voice_core::devices();
    println!("outputs: {:?}", d.outputs.iter().map(|x| &x.id).collect::<Vec<_>>());
    println!("inputs: {:?}", d.inputs.iter().map(|x| &x.id).collect::<Vec<_>>());
    let want = std::env::args().nth(1).unwrap_or_default();
    let dev = if want.is_empty() { host.default_output_device() } else { host.output_devices().unwrap().find(|x| x.name().map(|n| n == want).unwrap_or(false)) };
    let Some(dev) = dev else { println!("no such output"); return };
    println!("opening: {:?}", dev.name());
    match dev.default_output_config() { Ok(c) => println!("default config: {:?}", c), Err(e) => println!("default config error: {e}") }
    let ring = Arc::new(parking_lot::Mutex::new(std::collections::VecDeque::<i16>::new()));
    let errs = Arc::new(parking_lot::Mutex::new(Vec::<String>::new()));
    let e2 = errs.clone();
    match decibel_voice_core::audio::open_output(&want, ring.clone(), Arc::new(move |e| e2.lock().push(e))) {
        Ok(h) => {
            println!("decibel opened output: {}", h.info);
            let calls = Arc::new(AtomicUsize::new(0));
            let c2 = calls.clone();
            // count consumption: keep the ring filled with silence and watch it drain
            for _ in 0..20 {
                { let mut q = ring.lock(); while q.len() < 9600 { q.push_back(0) } }
                std::thread::sleep(std::time::Duration::from_millis(100));
                c2.fetch_add(1, Ordering::Relaxed);
            }
            let left = ring.lock().len();
            println!("after 2 s: ring has {left} samples left (lower = the device is consuming audio)");
            drop(h);
        }
        Err(e) => println!("decibel open_output FAILED: {e}"),
    }
    println!("errors: {:?}", errs.lock());
}
