#![no_std]
//! The contract `soroforge demo` deploys: a counter only its admin may upgrade.
use soroban_sdk::{contract, contractimpl, contracttype, Address, BytesN, Env};

#[contracttype]
enum DataKey {
    Admin,
    Count,
}

#[contract]
pub struct Counter;

#[contractimpl]
impl Counter {
    pub fn __constructor(env: Env, admin: Address) {
        env.storage().instance().set(&DataKey::Admin, &admin);
        env.storage().instance().set(&DataKey::Count, &0u32);
    }

    /// Distinguishes the two bytecode versions the demo moves between.
    pub fn version(_env: Env) -> u32 {
        if cfg!(feature = "v2") {
            2
        } else {
            1
        }
    }

    pub fn count(env: Env) -> u32 {
        env.storage().instance().get(&DataKey::Count).unwrap()
    }

    /// Adds 1 in v1 and 10 in v2, and returns the new count.
    pub fn increment(env: Env) -> u32 {
        let step = if cfg!(feature = "v2") { 10 } else { 1 };
        let count = Self::count(env.clone()) + step;
        env.storage().instance().set(&DataKey::Count, &count);
        count
    }

    /// The entrypoint `soroforge upgrade` invokes. Only the admin may call it.
    pub fn upgrade(env: Env, new_wasm_hash: BytesN<32>) {
        let admin: Address = env.storage().instance().get(&DataKey::Admin).unwrap();
        admin.require_auth();
        env.deployer().update_current_contract_wasm(new_wasm_hash);
    }
}
