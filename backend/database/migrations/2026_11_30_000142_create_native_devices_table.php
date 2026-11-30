<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

// Schema-only twin of backend-go/db/migrations/00142_native_devices.sql: the Android app's own notification
// channel (no FCM). Written by the Go-only /api/v1/push/native* endpoints. No model here.
return new class extends Migration
{
    public function up(): void
    {
        Schema::create('native_devices', function (Blueprint $table) {
            $table->id();
            $table->foreignId('user_id')->constrained()->cascadeOnDelete();
            $table->char('token_hash', 64)->unique();          // sha256 hex of the device secret
            $table->string('locale', 5)->default('fa');
            $table->unsignedBigInteger('cursor_id')->default(0); // last inbox row the device confirmed
            $table->timestamp('last_polled_at')->nullable();
            $table->timestamps();
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('native_devices');
    }
};
