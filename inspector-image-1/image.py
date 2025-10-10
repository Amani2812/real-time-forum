#!/usr/bin/env python3
# Import libraries
import argparse   # For handling command-line arguments
import sys        # For system functions (stderr, exit)
from PIL import Image          # For opening and working with images
from PIL.ExifTags import TAGS, GPSTAGS  # For decoding EXIF metadata
import struct    # For reading binary structures (used in PNG chunks)


def convert_to_degrees(value):
    """
    Convert GPS coordinates to degrees format
    EXIF stores GPS data as (degrees, minutes, seconds).
    This converts it into decimal degrees (standard GPS format).
    """
    d, m, s = value
    return d + (m / 60.0) + (s / 3600.0)


def get_gps_data(image_path):
    """
    Extract GPS coordinates (latitude & longitude) from image EXIF data.
    """
    try:
        image = Image.open(image_path)     # Open the image
        exif_data = image._getexif()       # Extract EXIF metadata
        
        if not exif_data:  # No EXIF data found
            return None, None
        
        gps_info = {}
        # Loop through EXIF tags
        for tag, value in exif_data.items():
            tag_name = TAGS.get(tag, tag)  # Get human-readable tag name
            if tag_name == 'GPSInfo':      # Look specifically for GPS data
                for gps_tag in value:
                    gps_tag_name = GPSTAGS.get(gps_tag, gps_tag)
                    gps_info[gps_tag_name] = value[gps_tag]
        
        if not gps_info:  # If no GPS data present
            return None, None
        
        lat = None
        lon = None
        
        # Extract latitude
        if 'GPSLatitude' in gps_info and 'GPSLatitudeRef' in gps_info:
            lat = convert_to_degrees(gps_info['GPSLatitude'])
            if gps_info['GPSLatitudeRef'] == 'S':  # South = negative
                lat = -lat
        
        # Extract longitude
        if 'GPSLongitude' in gps_info and 'GPSLongitudeRef' in gps_info:
            lon = convert_to_degrees(gps_info['GPSLongitude'])
            if gps_info['GPSLongitudeRef'] == 'W':  # West = negative
                lon = -lon
        
        return lat, lon
    
    except Exception as e:
        print(f"Error reading EXIF data: {e}", file=sys.stderr)
        return None, None


def extract_lsb_data(image_path):
    """
    Extract hidden data using LSB (Least Significant Bit) steganography.
    Reads the least significant bit of each pixel channel and reconstructs data.
    """
    try:
        image = Image.open(image_path)
        
        # Convert to RGB if needed (ensures uniform format)
        if image.mode != 'RGB':
            image = image.convert('RGB')
        
        pixels = list(image.getdata())   # Get all pixel values
        binary_data = ""
        
        # Extract the least significant bit from each pixel channel (R, G, B)
        for pixel in pixels:
            for color in pixel:
                binary_data += str(color & 1)  # Get last bit
        
        # Convert binary data into bytes
        all_bytes = []
        for i in range(0, len(binary_data), 8):  # Process 8 bits at a time
            byte = binary_data[i:i+8]
            if len(byte) == 8:
                all_bytes.append(int(byte, 2))  # Convert binary string → int
        
        # Convert bytes into text
        try:
            decoded = bytes(all_bytes).decode('utf-8', errors='ignore')
            
            # Look for PGP key markers inside the decoded text
            start_marker = "-----BEGIN PGP PUBLIC KEY BLOCK-----"
            end_marker = "-----END PGP PUBLIC KEY BLOCK-----"
            
            start_idx = decoded.find(start_marker)
            if start_idx != -1:
                end_idx = decoded.find(end_marker, start_idx)
                if end_idx != -1:
                    pgp_key = decoded[start_idx:end_idx + len(end_marker)]
                    return pgp_key  # Return full key if found
            
            return None  # No PGP key found
        
        except Exception:
            return None
    
    except Exception as e:
        print(f"Error extracting steganographic data: {e}", file=sys.stderr)
        return None


def extract_metadata_method(image_path):
    """
    Try to extract hidden data from image metadata or comment fields.
    Some formats allow comments/extra info where data can be hidden.
    """
    try:
        image = Image.open(image_path)
        
        # Check if image has "info" fields (comments, descriptions, etc.)
        if hasattr(image, 'info'):
            for key, value in image.info.items():
                if isinstance(value, (str, bytes)):
                    # Decode metadata if it’s bytes
                    data = value if isinstance(value, str) else value.decode('utf-8', errors='ignore')
                    if "BEGIN PGP" in data:
                        # Extract the PGP block
                        start_marker = "-----BEGIN PGP PUBLIC KEY BLOCK-----"
                        end_marker = "-----END PGP PUBLIC KEY BLOCK-----"
                        
                        start_idx = data.find(start_marker)
                        if start_idx != -1:
                            end_idx = data.find(end_marker, start_idx)
                            if end_idx != -1:
                                return data[start_idx:end_idx + len(end_marker)]
                        return data  # Return data anyway if partially found
        
        return None
    except Exception:
        return None


def extract_png_chunks(image_path):
    """
    Extract data hidden in PNG chunks (like tEXt, zTXt, iTXt).
    These chunks can contain text comments where hidden data may be placed.
    """
    try:
        with open(image_path, 'rb') as f:
            # Validate PNG signature
            signature = f.read(8)
            if signature != b'\x89PNG\r\n\x1a\n':
                return None
            
            hidden_data = []
            
            # Loop through all chunks in the PNG
            while True:
                # Read chunk length (4 bytes)
                length_bytes = f.read(4)
                if len(length_bytes) < 4:
                    break
                
                length = struct.unpack('>I', length_bytes)[0]  # Convert to integer
                
                # Read chunk type (4 bytes, e.g., "tEXt")
                chunk_type = f.read(4)
                if len(chunk_type) < 4:
                    break
                
                # Read actual chunk data
                chunk_data = f.read(length)
                
                # Read CRC (4 bytes, ignored here)
                crc = f.read(4)
                
                # If it’s a text chunk, try to decode it
                if chunk_type in [b'tEXt', b'zTXt', b'iTXt']:
                    try:
                        text = chunk_data.decode('utf-8', errors='ignore')
                        hidden_data.append(text)
                        
                        # Remove keyword prefix (format: keyword\x00data)
                        if '\x00' in text:
                            text = text.split('\x00', 1)[1]
                        
                        if "BEGIN PGP" in text:
                            return text
                    except:
                        pass
                
                # Also check for non-standard custom chunks (e.g., "pXYZ")
                if chunk_type.decode('utf-8', errors='ignore').startswith('p'):
                    try:
                        text = chunk_data.decode('utf-8', errors='ignore')
                        if "BEGIN PGP" in text:
                            return text
                    except:
                        pass
            
            return None
    
    except Exception:
        return None


def display_map(image_path):
    """
    Display GPS coordinates from image (if present).
    """
    lat, lon = get_gps_data(image_path)
    
    if lat is not None and lon is not None:
        print(f"Lat/Lon:\t({lat:.4g}) / ({lon:.4g})")  # Print coordinates
    else:
        print("No GPS data found in image.")


def display_steganography(image_path):
    """
    Display hidden steganographic data from image.
    Tries multiple extraction methods in order.
    """
    # Method 1: PNG chunk extraction
    pgp_key = extract_png_chunks(image_path)
    
    # Method 2: Metadata fields
    if not pgp_key:
        pgp_key = extract_metadata_method(image_path)
    
    # Method 3: LSB steganography
    if not pgp_key:
        pgp_key = extract_lsb_data(image_path)
    
    # Display result
    if pgp_key:
        print(pgp_key)
    else:
        print("No hidden PGP key found in image.")


def main():
    # Command-line argument parser setup
    parser = argparse.ArgumentParser(
        description='Steganography Analysis Tool - Extract hidden information from images'
    )
    
    parser.add_argument(
        '-map',
        action='store_true',
        help='Extract and display GPS coordinates from image EXIF data'
    )
    parser.add_argument(
        '-steg',
        action='store_true',
        help='Extract and display hidden steganographic data (PGP keys)'
    )
    parser.add_argument(
        'image_path',
        help='Path to the image file to analyze'
    )
    
    args = parser.parse_args()
    
    # Ensure at least one option is chosen
    if not args.map and not args.steg:
        parser.print_help()
        print("\nError: Please specify either -map or -steg option", file=sys.stderr)
        sys.exit(1)
    
    # Run chosen analysis
    if args.map:
        display_map(args.image_path)
    
    if args.steg:
        display_steganography(args.image_path)


# Standard Python entry point
if __name__ == "__main__":
    main()
