// ============================================================
// File      : main.rs
// Proyek    : ContentHub (packages/dsl-rust CLI)
// Deskripsi : Binary CLI tipis (parse, validate, safe-zone) untuk dipanggil Go API / CI pipeline
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

#![forbid(unsafe_code)]

use std::env;
use std::fs;
use std::process;

use contenthub_dsl::ast::OverlayBox;
use contenthub_dsl::{
    parse_dsl_document, validate_dsl_bundle_json, validate_safe_zone_json,
};

fn main() {
    let args: Vec<String> = env::args().collect();
    if args.len() < 2 {
        print_usage();
        process::exit(2);
    }

    let exit_code = match args[1].as_str() {
        "parse" => run_parse_command(&args[2..]),
        "validate" => run_validate_command(&args[2..]),
        "safe-zone" => run_safe_zone_command(&args[2..]),
        _ => {
            // Backward-compatible 2-arg form: contenthub-dsl-cli <script.md> <ruleset.json>
            if args.len() == 3 {
                run_validate_command(&args[1..])
            } else {
                print_usage();
                2
            }
        }
    };

    process::exit(exit_code);
}

fn run_parse_command(args: &[String]) -> i32 {
    if args.len() != 1 {
        eprintln!("Usage: contenthub-dsl-cli parse <script.md>");
        return 2;
    }

    let script = match read_file(&args[0], "script") {
        Ok(content) => content,
        Err(code) => return code,
    };

    let doc = parse_dsl_document(&script);
    match serde_json::to_string_pretty(&doc) {
        Ok(serialized) => {
            println!("{serialized}");
            0
        }
        Err(err) => {
            eprintln!("error serializing AST: {err}");
            1
        }
    }
}

fn run_validate_command(args: &[String]) -> i32 {
    if args.len() < 2 {
        eprintln!(
            "Usage: contenthub-dsl-cli validate <script.md> <ruleset.json>... [--safe-zone <safe-zone.rules.json>] [--platform <tiktok|youtube_shorts|instagram_reels>]"
        );
        return 2;
    }

    let script_path = &args[0];
    let mut ruleset_paths: Vec<String> = Vec::new();
    let mut safe_zone_path: Option<String> = None;
    let mut default_platform: Option<String> = None;

    let mut idx = 1;
    while idx < args.len() {
        match args[idx].as_str() {
            "--safe-zone" if idx + 1 < args.len() => {
                safe_zone_path = Some(args[idx + 1].clone());
                idx += 2;
            }
            "--platform" if idx + 1 < args.len() => {
                default_platform = Some(args[idx + 1].clone());
                idx += 2;
            }
            flag if flag.starts_with("--") => {
                eprintln!("unknown or incomplete flag: {flag}");
                return 2;
            }
            path => {
                ruleset_paths.push(path.to_string());
                idx += 1;
            }
        }
    }

    if ruleset_paths.is_empty() {
        eprintln!("at least one ruleset JSON file must be provided");
        return 2;
    }

    let script = match read_file(script_path, "script") {
        Ok(content) => content,
        Err(code) => return code,
    };

    let mut ruleset_contents: Vec<String> = Vec::with_capacity(ruleset_paths.len());
    for path in &ruleset_paths {
        match read_file(path, "ruleset") {
            Ok(content) => ruleset_contents.push(content),
            Err(code) => return code,
        }
    }

    let safe_zone_content = match &safe_zone_path {
        Some(path) => match read_file(path, "safe-zone ruleset") {
            Ok(content) => Some(content),
            Err(code) => return code,
        },
        None => None,
    };

    let ruleset_refs: Vec<&str> = ruleset_contents.iter().map(String::as_str).collect();
    match validate_dsl_bundle_json(
        &script,
        &ruleset_refs,
        safe_zone_content.as_deref(),
        default_platform.as_deref(),
    ) {
        Ok(report) => {
            println!("{}", serde_json::to_string_pretty(&report).unwrap_or_default());
            if report.passed { 0 } else { 3 }
        }
        Err(err) => {
            eprintln!("validation error: {err}");
            1
        }
    }
}

fn run_safe_zone_command(args: &[String]) -> i32 {
    if args.is_empty() {
        eprintln!(
            "Usage: contenthub-dsl-cli safe-zone <safe-zone.rules.json> --platform <p> --x <n> --y <n> --width <n> --height <n> [--frame-width 1080] [--frame-height 1920] [--disclaimer]"
        );
        return 2;
    }

    let contract_path = &args[0];
    let mut platform = String::new();
    let mut x: Option<i64> = None;
    let mut y: Option<i64> = None;
    let mut width: Option<i64> = None;
    let mut height: Option<i64> = None;
    let mut frame_width: i64 = 1080;
    let mut frame_height: i64 = 1920;
    let mut has_disclaimer = false;

    let mut idx = 1;
    while idx < args.len() {
        match args[idx].as_str() {
            "--platform" if idx + 1 < args.len() => {
                platform = args[idx + 1].clone();
                idx += 2;
            }
            "--x" if idx + 1 < args.len() => {
                x = args[idx + 1].parse().ok();
                idx += 2;
            }
            "--y" if idx + 1 < args.len() => {
                y = args[idx + 1].parse().ok();
                idx += 2;
            }
            "--width" if idx + 1 < args.len() => {
                width = args[idx + 1].parse().ok();
                idx += 2;
            }
            "--height" if idx + 1 < args.len() => {
                height = args[idx + 1].parse().ok();
                idx += 2;
            }
            "--frame-width" if idx + 1 < args.len() => {
                frame_width = args[idx + 1].parse().unwrap_or(1080);
                idx += 2;
            }
            "--frame-height" if idx + 1 < args.len() => {
                frame_height = args[idx + 1].parse().unwrap_or(1920);
                idx += 2;
            }
            "--disclaimer" => {
                has_disclaimer = true;
                idx += 1;
            }
            flag => {
                eprintln!("unknown or incomplete flag: {flag}");
                return 2;
            }
        }
    }

    let (Some(x), Some(y), Some(width), Some(height)) = (x, y, width, height) else {
        eprintln!("--x, --y, --width, and --height are required integer arguments");
        return 2;
    };
    if platform.is_empty() {
        eprintln!("--platform is required (tiktok | youtube_shorts | instagram_reels)");
        return 2;
    }

    let contract_json = match read_file(contract_path, "safe-zone ruleset") {
        Ok(content) => content,
        Err(code) => return code,
    };

    match validate_safe_zone_json(
        &platform,
        OverlayBox {
            x,
            y,
            width,
            height,
        },
        frame_width,
        frame_height,
        has_disclaimer,
        &contract_json,
    ) {
        Ok(report) => {
            println!("{}", serde_json::to_string_pretty(&report).unwrap_or_default());
            if report.passed { 0 } else { 3 }
        }
        Err(err) => {
            eprintln!("safe-zone validation error: {err}");
            1
        }
    }
}

fn read_file(path: &str, label: &str) -> Result<String, i32> {
    fs::read_to_string(path).map_err(|err| {
        eprintln!("error reading {label} file '{path}': {err}");
        1
    })
}

fn print_usage() {
    eprintln!(
        "ContentHub DSL Validator CLI\n\
         Subcommands:\n\
         \tparse <script.md>\n\
         \tvalidate <script.md> <ruleset.json>... [--safe-zone <safe-zone.rules.json>] [--platform <platform>]\n\
         \tsafe-zone <safe-zone.rules.json> --platform <p> --x <n> --y <n> --width <n> --height <n> [--frame-width 1080] [--frame-height 1920] [--disclaimer]"
    );
}
