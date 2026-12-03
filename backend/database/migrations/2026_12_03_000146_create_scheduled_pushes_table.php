<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

// Schema-only twin of backend-go/db/migrations/00146_scheduled_pushes.sql: the reminders of the Go reminder feed
// (vitals plan, cycle, to-do, custom) already pushed by Web Push. Written by the Go-only care sender. No model here.
return new class extends Migration
{
    public function up(): void
    {
        Schema::create('scheduled_pushes', function (Blueprint $table) {
            $table->id();
            $table->foreignId('user_id')->constrained()->cascadeOnDelete();
            $table->string('push_key', 120)->unique(); // "<user>:<kind>:<ref>:<Y-m-d>:<HH:MM>"
            $table->dateTime('sent_at');
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('scheduled_pushes');
    }
};
